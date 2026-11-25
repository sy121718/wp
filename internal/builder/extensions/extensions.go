// Package extensions 是应用编译与契约生成共用的扩展装载清单。
package extensions

import (
	_ "go_wp/internal/builder/extensions/addtocart"
	_ "go_wp/internal/builder/extensions/articlelist"
	_ "go_wp/internal/builder/extensions/cardstack"
	_ "go_wp/internal/builder/extensions/carticon"
	_ "go_wp/internal/builder/extensions/checkoutform"
	_ "go_wp/internal/builder/extensions/nav"
	_ "go_wp/internal/builder/extensions/orderlist"
	_ "go_wp/internal/builder/extensions/product"
	_ "go_wp/internal/builder/extensions/productcard"
	_ "go_wp/internal/builder/extensions/productlist"
	_ "go_wp/internal/builder/extensions/productselector"
	_ "go_wp/internal/builder/extensions/searchresults"
	_ "go_wp/internal/builder/extensions/userforms"
)
