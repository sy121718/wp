package feature

import (
	"context"
	"errors"
	"testing"

	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	projectservice "go_wp/internal/module/project/service"
)

// 先用真实区块服务成功写库，再将失败返回调用者，验证文章事务是否覆盖首次建块。
type failAfterBodyCreate struct {
	blockcontract.BlockService
	id  string
	err error
}

func (f *failAfterBodyCreate) Create(ctx context.Context, req *blockcontract.CreateReq) (*blockcontract.BlockResp, error) {
	block, err := f.BlockService.Create(ctx, req)
	if err != nil {
		return nil, err
	}
	f.id = block.ID
	return nil, f.err
}

func TestArticleVisualBodyTransaction(t *testing.T) {
	_, db, svc, pid := newArticlePagingEnv(t)
	if db == nil {
		return
	}
	ctx := t.Context()
	blocks := blockservice.NewService(db, projectservice.NewService(db), nil)
	failure := &failAfterBodyCreate{BlockService: blocks, err: errors.New("模拟区块写完后失败")}
	svc.Link(contentservice.ContentLinkDeps{Blocks: failure})
	create := &contentdto.CreateReq{ProjectID: pid, EntityType: "article", Slug: "atomic", Data: map[string]any{"title": "同名文章", "body": "<p>原文</p>"}, VisualBody: true}
	assertRollback := func(err error) {
		t.Helper()
		if !errors.Is(err, failure.err) || failure.id == "" {
			t.Fatalf("未经过区块写入失败点 %v", err)
		}
		if _, err := blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: pid, ID: failure.id}); !errors.Is(err, blockcontract.ErrNotFound) {
			t.Fatalf("区块 %s 未随文章回滚 %v", failure.id, err)
		}
		failure.id = ""
	}
	_, err := svc.Create(ctx, create)
	assertRollback(err)
	create.VisualBody = false
	article, err := svc.Create(ctx, create)
	if err != nil {
		t.Fatal(err)
	}
	read := func() *contentdto.ContentResp {
		t.Helper()
		item, err := svc.Get(ctx, &contentdto.GetReq{ProjectID: pid, ID: article.ID})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	_, err = contentservice.OpenArticleVisualBody(ctx, svc, pid, article.ID)
	assertRollback(err)
	if read().Revision != article.Revision {
		t.Fatal("失败的转换更新了文章版本")
	}

	svc.Link(contentservice.ContentLinkDeps{Blocks: blocks})
	type result struct {
		id  string
		err error
	}
	done := make(chan result, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			id, err := contentservice.OpenArticleVisualBody(ctx, svc, pid, article.ID)
			done <- result{id, err}
		}()
	}
	close(start)
	first, second := <-done, <-done
	if first.err != nil || second.err != nil || first.id == "" || first.id != second.id {
		t.Fatalf("重复请求没有复用同一区块 %+v %+v", first, second)
	}
	if visual := read(); visual.Revision != article.Revision+1 || visual.Data["bodyBlockId"] != first.id || visual.Data["bodyMode"] != "visual" {
		t.Fatalf("首次转换应仅提交一个版本 %+v", visual)
	}
	for _, field := range []string{"bodyMode", "bodyBlockId"} {
		if _, err := svc.Update(ctx, &contentdto.UpdateReq{ProjectID: pid, ID: article.ID, Data: map[string]any{field: "forged"}}); err == nil {
			t.Fatalf("普通 API 接受了伪造的 %s", field)
		}
	}
	if _, err := svc.Update(ctx, &contentdto.UpdateReq{ProjectID: pid, ID: article.ID, Data: map[string]any{"title": "另一篇", "body": "<p>修改后</p>"}}); err != nil {
		t.Fatal(err)
	}
	if got := read(); got.Data["bodyMode"] != "visual" || got.Data["bodyBlockId"] != first.id {
		t.Fatalf("普通更新清除了已绑定画布 %+v", got.Data)
	}
}
