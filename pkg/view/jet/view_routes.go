package jet

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strings"

	"go_wp/pkg/web"
)

// ViewDeclarations 只读取模板文件头连续的路由注释。正文示例、脚本、用户数据均不参与绑定。
func (r *HTMLRender) ViewDeclarations() (map[string]web.ViewBinding, error) {
	if r.files == nil {
		return nil, fmt.Errorf("Jet 路由声明需要可枚举的模板源")
	}
	var names []string
	for name := range r.files.paths {
		if strings.HasSuffix(name, ".html") {
			names = append(names, name)
		}
	}
	for name := range r.files.inline {
		if strings.HasSuffix(name, ".html") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := map[string]web.ViewBinding{}
	for _, name := range names {
		f, err := r.files.Open(name)
		if err != nil {
			return nil, err
		}
		err = ReadViewHeader(f, name, out)
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ReadViewHeader 将单个文件的头部声明并入索引，供启动装配与离线检查共用。
func ReadViewHeader(f io.Reader, name string, out map[string]web.ViewBinding) error {
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1024*1024)
	for line := 1; s.Scan(); line++ {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			continue
		}
		if !strings.HasPrefix(text, "{* @route") {
			break
		}
		fields := strings.Fields(text)
		if (len(fields) != 5 && len(fields) != 6) || fields[1] != "@route" || fields[len(fields)-1] != "*}" || !strings.HasPrefix(fields[3], "/") {
			return fmt.Errorf("%s:%d 非法 @route 声明", name, line)
		}
		key := fields[2] + " " + fields[3]
		v := web.ViewBinding{Template: name}
		if len(fields) == 6 {
			if fields[4] == "bare" {
				v.Bare = true
			} else if block, ok := strings.CutPrefix(fields[4], "block="); ok && block != "" {
				v.Block = block
			} else {
				return fmt.Errorf("%s:%d 非法 @route 选项 %q", name, line, fields[4])
			}
		}
		if old, ok := out[key]; ok {
			return fmt.Errorf("%s:%d 重复声明 %s，已在 %s 声明", name, line, key, old.Template)
		}
		out[key] = v
	}
	return s.Err()
}

func (r *HTMLRender) CheckView(v web.ViewBinding) error {
	t, err := r.set.InspectTemplate(v.Template)
	if err != nil {
		return err
	}
	if v.Block != "" && !t.HasBlock(v.Block) {
		return fmt.Errorf("模板 %s 缺少 block %q", v.Template, v.Block)
	}
	return nil
}
