package trade

import (
	"context"
	"net/http"
	"testing"
)

func TestSpareLeavesRoom(t *testing.T) {
	// 10 searches in 5 minutes may be used, 4 in 10 seconds.
	l := NewLimiter(1, parseRules("4:10:60,10:300:300"))
	l.SetEvenPacing(false)
	if !l.Spare(0.5) {
		t.Fatal("nothing used: there is room")
	}
	l.Wait(context.Background())
	if !l.Spare(0.5) {
		t.Fatal("1 of 4 used: there is room")
	}
	l.Wait(context.Background())
	if l.Spare(0.5) {
		t.Fatal("2 of 4 used: half is gone")
	}

	// What else runs on this address counts too, and an account's own limit.
	seen := NewLimiter(1, parseRules("4:10:60,10:300:300"))
	seen.SetEvenPacing(false)
	seen.Observe(&http.Response{StatusCode: 200, Header: http.Header{"X-Rate-Limit-Ip-State": {"0:10:0,6:300:0"}}})
	if seen.Spare(0.5) {
		t.Fatal("6 of 10 used by others: half is gone")
	}
	account := NewLimiter(1, parseRules("4:10:60,10:300:300"))
	account.SetEvenPacing(false)
	account.Observe(&http.Response{StatusCode: 200, Header: http.Header{"X-Rate-Limit-Account": {"3:5:60"}, "X-Rate-Limit-Account-State": {"2:5:0"}}})
	if account.Spare(0.5) {
		t.Fatal("2 of the account's 3 used: half is gone")
	}
}
