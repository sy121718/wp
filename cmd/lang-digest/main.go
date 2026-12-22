// Command lang-digest 打印 public/lang 的内容摘要，供发行清单记录。
package main

import (
	"fmt"

	"go_wp/public/lang"
)

func main() {
	fmt.Println(lang.Digest())
}
