package builder

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

// runNodeProbe 执行 node 探针并只返回 stdout。
//
// 为什么不能用 CombinedOutput：node 会往 stderr 打运行时警告（例如
// MODULE_TYPELESS_PACKAGE_JSON —— 仓库没有 package.json 的 type 字段）。
// 警告混进 stdout 会让探针输出的 JSON 解析失败，而失败信息看起来像
// 「脚本输出坏了」，实际只是警告。分开取流以后，stderr 只在出错时才输出。
//
// 探针脚本本身仍是 `--input-type=module --eval`，与迁移前的调用方式一致。
func runNodeProbe(t *testing.T, nodeBin string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.Command(nodeBin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, &probeError{err: err, stderr: strings.TrimSpace(stderr.String())}
	}
	return out, nil
}

// probeError 把 node 的退出错误与 stderr 一起带出来，失败信息才可读。
type probeError struct {
	err    error
	stderr string
}

func (e *probeError) Error() string {
	if e.stderr == "" {
		return e.err.Error()
	}
	return e.err.Error() + "\nstderr: " + e.stderr
}
