package faucet

import (
	"math/big"
	"testing"
)

func TestIsMature(t *testing.T) {
	if !IsMature(50, 150, 100) {
		t.Fatal("a coinbase with 100 confirmations is spendable")
	}
	if IsMature(51, 150, 100) {
		t.Fatal("99 confirmations is still immature")
	}
}

func TestMatureZEC(t *testing.T) {
	notes := []Note{
		{Height: 1, Value: "6.25"},
		{Height: 50, Value: "1"},
		{Height: 51, Value: "100"},
	}
	got, err := MatureZEC(150, 100, notes)
	if err != nil {
		t.Fatal(err)
	}
	if got != "7.25 ZEC" {
		t.Fatalf("got %s", got)
	}
	total, err := SumZEC(notes)
	if err != nil {
		t.Fatal(err)
	}
	if total != "107.25 ZEC" {
		t.Fatalf("total %s", total)
	}
}

func TestFormatSmallAmount(t *testing.T) {
	sum := new(big.Float).SetPrec(128)
	if got := formatZEC(sum); got != "0 ZEC" {
		t.Fatalf("got %s", got)
	}
}
