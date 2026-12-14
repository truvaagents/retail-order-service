package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInclusiveVolumeTierContract(t *testing.T) {
	// ORD-04: one adjustment on the entire subtotal, inclusive minima.
	// ORD-05/06: WELCOME100 adds 100 cents after volume; totals below
	// are independent contract examples, not computed by pricing helpers.
	for _, tc := range []struct {
		quantity int
		code string
		discount, total int
	}{
		{9, "", 0, 9000},
		{10, "", 500, 9500},
		{11, "", 550, 10450},
		{24, "", 1200, 22800},
		{25, "", 2500, 22500},
		{26, "", 2600, 23400},
		{9, "WELCOME100", 100, 8900},
		{10, "WELCOME100", 600, 9400},
		{11, "WELCOME100", 650, 10350},
		{24, "WELCOME100", 1300, 22700},
		{25, "WELCOME100", 2600, 22400},
		{26, "WELCOME100", 2700, 23300},
	} {
		t.Run(fmt.Sprintf("q%d_%s", tc.quantity, tc.code), func(t *testing.T) {
			request := CheckoutRequest{OrderID: "tier-regression", SKU: "COFFEE-250", Quantity: tc.quantity, PromotionCode: tc.code}
			product, discount, err := priceRequest(request)
			if err != nil || product.UnitPrice != 1000 || product.Currency != "USD" {
				t.Fatalf("admitted pricing input: product=%+v error=%v", product, err)
			}
			if discount != tc.discount {
				t.Errorf("ORD-04/06 discount=%d want=%d", discount, tc.discount)
			}
			s, m := testService()
			response, receipt := submit(t, s, request)
			if response.Code != http.StatusCreated || receipt.HTTPStatus != http.StatusCreated || receipt.ErrorCode != "" {
				t.Fatalf("acceptance: status=%d receipt=%+v", response.Code, receipt)
			}
			if receipt.Discount != tc.discount || receipt.UnitPrice != 1000 || receipt.Currency != "USD" || receipt.LedgerTotal == nil || *receipt.LedgerTotal != tc.total || receipt.LedgerWrites == nil || *receipt.LedgerWrites != 1 {
				t.Errorf("accepted outcome: receipt=%+v want discount=%d total=%d writes=1", receipt, tc.discount, tc.total)
			}
			read := httptest.NewRecorder()
			s.routes().ServeHTTP(read, httptest.NewRequest(http.MethodGet, "/orders/"+request.OrderID, nil))
			var saved Order
			if err := json.Unmarshal(read.Body.Bytes(), &saved); err != nil {
				t.Fatal(err)
			}
			if read.Code != http.StatusOK || saved.Request != request || saved.Receipt.Discount != tc.discount || saved.Receipt.UnitPrice != 1000 || saved.Receipt.Currency != "USD" || saved.Ledger.Total != tc.total || saved.Ledger.Writes != 1 {
				t.Errorf("ORD-07 saved outcome: status=%d order=%+v want discount=%d total=%d writes=1", read.Code, saved, tc.discount, tc.total)
			}
			before := m.orders[request.OrderID]
			s.build.Revision = "build-next"
			replayResponse, replay := submit(t, s, request)
			if replayResponse.Code != http.StatusOK || replayResponse.Header().Get("Idempotency-Replayed") != "true" || replay.Discount != tc.discount || replay.LedgerTotal == nil || *replay.LedgerTotal != tc.total || replay.LedgerWrites == nil || *replay.LedgerWrites != 1 || replay.OrderRevision != before.Receipt.Revision {
				t.Errorf("ORD-08 replay outcome: status=%d receipt=%+v", replayResponse.Code, replay)
			}
			beforeJSON, err := json.Marshal(before)
			if err != nil { t.Fatal(err) }
			afterJSON, err := json.Marshal(m.orders[request.OrderID])
			if err != nil { t.Fatal(err) }
			if string(beforeJSON) != string(afterJSON) || len(m.orders) != 1 {
				t.Fatal("identical replay changed immutable accepted order")
			}
		})
	}
}
