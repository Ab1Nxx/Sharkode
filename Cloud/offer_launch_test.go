package main

import (
	"errors"
	"testing"
	"time"
)

func TestLaunchOfferCreditedOnlyOnce(t *testing.T) {
	b, err := openBusiness(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	const owner = "fixture-gift"
	until := time.Now().AddDate(0, 1, 0).Truncate(time.Second)
	for i, sku := range []string{memberSKU, quarterlySKU, yearlySKU} {
		id := []string{"123", "124", "125"}[i]
		tx := appleTx{TransactionID: id, OriginalTransactionID: id, ProductID: sku, OfferType: 3, SignedDate: 1, Quantity: 1, ExpiresDate: until.UnixMilli()}
		if err := b.apply(owner, tx, false); !errors.Is(err, errDenied) {
			t.Fatal("unbound offer unexpectedly credited", err)
		}
		for i := 0; i < 2; i++ {
			if err := b.apply(owner, tx, true); err != nil {
				t.Fatal(err)
			}
		}
		if err := b.apply("other", tx, true); !errors.Is(err, errDenied) {
			t.Fatal("gift moved to another account", err)
		}
	}
	v, err := b.view(owner)
	if v.Limits != unlimitedPro() {
		t.Fatal("Pro has limits", v.Limits)
	}
	if err != nil || v.Credits != 0 || v.Until != until.Unix() {
		t.Fatalf("wrong gift entitlement: credits=%d until=%d err=%v", v.Credits, v.Until, err)
	}
}

func TestOldRefundDoesNotCancelAnotherActiveProTerm(t *testing.T) {
	b, err := openBusiness(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer b.db.Close()
	const owner = "term-switch"
	view, err := b.view(owner)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	a := appleTx{TransactionID: "251", OriginalTransactionID: "251", ProductID: memberSKU, SignedDate: 10, AppAccountToken: view.AppAccountToken, ExpiresDate: now.AddDate(0, 1, 0).UnixMilli()}
	if err = b.apply(owner, a, true); err != nil {
		t.Fatal(err)
	}
	y := a
	y.TransactionID = "252"
	y.ProductID = yearlySKU
	y.SignedDate = 11
	y.ExpiresDate = now.AddDate(1, 0, 0).UnixMilli()
	if err = b.apply(owner, y, true); err != nil {
		t.Fatal(err)
	}
	a.SignedDate = 12
	a.RevocationDate = 12
	if err = b.apply("", a, false); err != nil {
		t.Fatal(err)
	}
	v, e := b.view(owner)
	if e != nil || v.Until != y.ExpiresDate/1000 || v.Limits != unlimitedPro() {
		t.Fatal("new term lost on older refund", e)
	}
	y.SignedDate = 13
	y.RevocationDate = 13
	if err = b.apply("", y, false); err != nil {
		t.Fatal(err)
	}
	v, e = b.view(owner)
	if e != nil || v.Until != 0 {
		t.Fatal("refunded membership still effective", e)
	}
}
