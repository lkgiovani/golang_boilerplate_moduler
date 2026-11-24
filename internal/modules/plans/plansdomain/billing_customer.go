package plansdomain

// BillingCustomer links a user to the customer record a payment gateway
// keeps for them. It is reused across checkouts so a user never ends up with
// duplicate customers at the same gateway.
type BillingCustomer struct {
	UserID            int64
	GatewayName       string
	GatewayCustomerID string
}
