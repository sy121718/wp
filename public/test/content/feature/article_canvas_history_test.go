package feature

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"

	blockcontract "go_wp/internal/module/block/contract"
	blockservice "go_wp/internal/module/block/service"
	contentdto "go_wp/internal/module/content/dto"
	contentservice "go_wp/internal/module/content/service"
	projectservice "go_wp/internal/module/project/service"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web/actor"
)

type rejectArticleDocument struct{ err error }

func (r rejectArticleDocument) RecordBlockDocumentTx(context.Context, *gorm.DB, string, string, json.RawMessage, json.RawMessage) error {
	return r.err
}

func TestArticleCanvasHistory(t *testing.T) {
	_, db, svc, pid := newArticlePagingEnv(t)
	ctx := actor.WithActor(t.Context(), actor.Actor{ID: 72, Name: "排版小王"})
	projects := projectservice.NewService(db)
	blocks := blockservice.NewService(db, projects, nil)
	svc.Link(contentservice.ContentLinkDeps{Projects: projects, Blocks: blocks})
	bind := func(recorders ...blockcontract.DocumentRecorder) {
		blocks.Link(blockservice.BlockLinkDeps{DocumentRecorders: recorders, StalePropagator: func(context.Context, string) error { return nil }})
	}
	bind(svc)
	item, err := svc.Create(ctx, &contentdto.CreateReq{ProjectID: pid, EntityType: "article", Slug: "design", VisualBody: true, Data: map[string]any{"title": "画布记录", "body": "<p>原始段落</p>"}})
	if err != nil {
		t.Fatal(err)
	}
	id := item.Data["bodyBlockId"].(string)
	read := func() *blockcontract.BlockResp {
		t.Helper()
		block, err := blocks.Detail(ctx, &blockcontract.DetailReq{ProjectID: pid, ID: id})
		if err != nil {
			t.Fatal(err)
		}
		return block
	}
	write := func(expected int64, doc json.RawMessage) error {
		_, err := blocks.Update(ctx, &blockcontract.UpdateReq{ID: id, ExpectedVersion: uint64(expected), Document: doc})
		return err
	}
	block := read()
	next := bytes.Replace(block.Document, []byte("原始段落"), []byte("新段落"), 1)
	if err := write(block.Version, next); err != nil {
		t.Fatal(err)
	}
	if err := write(block.Version, block.Document); err == nil {
		t.Fatal("过期写入应当失败")
	}
	cur := read()
	var compact bytes.Buffer
	if err := json.Compact(&compact, cur.Document); err != nil {
		t.Fatal(err)
	}
	if err := write(cur.Version, compact.Bytes()); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ArticleHistory(ctx, &contentdto.ArticleHistoryQuery{ProjectID: pid, ID: item.ID})
	if err != nil || page.Total != 1 || len(page.Rows) != 2 || len(page.Rows[0].Fields) != 1 {
		t.Fatalf("画布仅发生一次实质变化 %+v %v", page, err)
	}
	row := page.Rows[0]
	if row.Kind != "visual" || row.Source != "canvas" || row.OperatorID != 72 || row.OperatorName != "排版小王" || row.Fields[0].Field != "bodyCanvas" || row.Fields[0].Mode != "canvas" {
		t.Fatalf("画布差异错误 %+v", row)
	}
	rows := articleHistoryRecords(t, db, pid, item.ID, 2)
	for _, record := range rows {
		for _, field := range record.Fields {
			if strings.Contains(field.Before+field.After, "原始段落") || strings.Contains(field.Before+field.After, "新段落") {
				t.Fatalf("正文或画布原文进入了历史 %+v", field)
			}
		}
	}
	fail := errors.New("模拟写入历史失败")
	bind(svc, rejectArticleDocument{fail})
	cur = read()
	if err := write(cur.Version, block.Document); !errors.Is(err, fail) {
		t.Fatalf("记录失败应返回错误 %v", err)
	}
	if got := read(); got.Version != cur.Version || !bytes.Equal(got.Document, cur.Document) {
		t.Fatal("画布未随记录失败回滚")
	}
	articleHistoryRecords(t, db, pid, item.ID, 2)
}
