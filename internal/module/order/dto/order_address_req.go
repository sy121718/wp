package orderdto

// OrderShippingAddressForm 是分包前修改收货地址的请求。
type OrderShippingAddressForm struct {
	ProjectID    string `form:"projectId" binding:"required,uuid"`
	OrderID      uint64 `form:"orderId" binding:"required"`
	Name         string `form:"shipName" binding:"required,max=60"`
	Phone        string `form:"shipPhone" binding:"required,max=40"`
	Country      string `form:"shipCountry" binding:"required,len=2"`
	Province     string `form:"shipProvince" binding:"max=40"`
	City         string `form:"shipCity" binding:"max=40"`
	District     string `form:"shipDistrict" binding:"max=40"`
	Address      string `form:"shipAddress" binding:"required,max=255"`
	Zip          string `form:"shipZip" binding:"max=20"`
	OperatorID   uint64 `form:"-"`
	OperatorName string `form:"-"`
}
