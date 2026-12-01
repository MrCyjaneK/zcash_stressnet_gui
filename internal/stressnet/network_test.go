package stressnet

import "testing"

func TestReceivePool(t *testing.T) {
	if ReceivePool(149) != "Orchard" {
		t.Fatal(ReceivePool(149))
	}
	if ReceivePool(249) != "Orchard" {
		t.Fatal(ReceivePool(249))
	}
	if ReceivePool(250) != "Ironwood" {
		t.Fatal(ReceivePool(250))
	}
}

func TestIronwoodTarget(t *testing.T) {
	if IronwoodTarget() != 270 {
		t.Fatal(IronwoodTarget())
	}
}

func TestParseAmount(t *testing.T) {
	got, err := parseAmount(" 1.5 ")
	if err != nil || got != "1.5" {
		t.Fatalf("got %q err %v", got, err)
	}
	if _, err := parseAmount("0"); err == nil {
		t.Fatal("zero should be rejected")
	}
	if _, err := parseAmount("nope"); err == nil {
		t.Fatal("text should be rejected")
	}
}

func TestParseCount(t *testing.T) {
	n, err := parseCount("10")
	if err != nil || n != 10 {
		t.Fatalf("got %d err %v", n, err)
	}
	if _, err := parseCount("0"); err == nil {
		t.Fatal("zero should be rejected")
	}
}
