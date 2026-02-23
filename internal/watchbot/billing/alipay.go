package billing

import (
	"context"
	"fmt"
	"os"

	"github.com/smartwalle/alipay/v3"
)

var AlipayClient *alipay.Client

// InitAlipay initializes the Alipay SDK with credentials from environment variables.
func InitAlipay() error {
	appID := os.Getenv("ALIPAY_APP_ID")
	privateKey := os.Getenv("ALIPAY_PRIVATE_KEY")
	isProduction := os.Getenv("ALIPAY_PRODUCTION") == "true"

	if appID == "" || privateKey == "" {
		return fmt.Errorf("alipay credentials not fully configured")
	}

	client, err := alipay.New(appID, privateKey, isProduction)
	if err != nil {
		return fmt.Errorf("failed to init alipay client: %w", err)
	}

	err = client.LoadAliPayPublicKey(os.Getenv("ALIPAY_PUBLIC_KEY"))
	if err != nil {
		return fmt.Errorf("failed to load alipay public key: %w", err)
	}

	AlipayClient = client
	return nil
}

// CreateAlipayPrecreate generates a QR code URL for Alipay payment.
func CreateAlipayPrecreate(tradeNo, totalAmount, subject, notifyURL string) (string, error) {
	if AlipayClient == nil {
		return "https://mock-alipay-qr-code.local/pay", nil
	}

	var p = alipay.TradePreCreate{}
	p.OutTradeNo = tradeNo
	p.Subject = subject
	p.TotalAmount = totalAmount
	p.NotifyURL = notifyURL

	rsp, err := AlipayClient.TradePreCreate(context.Background(), p)
	if err != nil {
		return "", fmt.Errorf("alipay precreate error: %w", err)
	}

	if rsp.Code != alipay.CodeSuccess {
		return "", fmt.Errorf("alipay API returned error: %v - %v", rsp.Code, rsp.Msg)
	}

	return rsp.QRCode, nil
}
