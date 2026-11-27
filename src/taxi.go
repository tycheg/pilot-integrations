package main

import (
	"context"
	"encoding/json"
	"math/big"
	"slices"
)

// matching is the driver matching service (Matching.findDriver): the
// drivers come from the configuration, the first one not yet offered the order.
type matching struct {
	drivers []string
}

func (m *matching) findDriver(_ context.Context, body []byte) (*Reply, error) {
	var req struct {
		TripID  string   `json:"tripId"`
		Exclude []string `json:"exclude"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	for _, d := range m.drivers {
		if !slices.Contains(req.Exclude, d) {
			return &Reply{Path: "/api/Trip/" + req.TripID + "/DriverFound", Args: map[string]string{"driverId": d}}, nil
		}
	}
	return &Reply{Path: "/api/Trip/" + req.TripID + "/NoDriverFound"}, nil
}

// payments is the payment service (Payments.charge): payments up to limit
// pass, larger ones are declined.
type payments struct {
	limit *big.Rat
}

func (p *payments) charge(_ context.Context, body []byte) (*Reply, error) {
	var req struct {
		PaymentID string `json:"paymentId"`
		Amount    struct {
			Amount   string `json:"amount"` // decimal as a string (RFC §31.3)
			Currency string `json:"currency"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	amount, ok := new(big.Rat).SetString(req.Amount.Amount)
	if !ok || amount.Cmp(p.limit) > 0 {
		return &Reply{Path: "/api/Order/" + req.PaymentID + "/PaymentDeclined", Args: map[string]string{"reason": "limit exceeded"}}, nil
	}
	return &Reply{Path: "/api/Order/" + req.PaymentID + "/PaymentCaptured", Args: map[string]string{"transactionId": "tx-" + req.PaymentID}}, nil
}
