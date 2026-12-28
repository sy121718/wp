package cartdto

type RecentResp struct {
	History     string
	ExpiresUnix int64
	Currency    string
	Items       []RecentProduct
}

type RecentProduct struct {
	Name, Label, Path string
	UnitPrice         int64
}
