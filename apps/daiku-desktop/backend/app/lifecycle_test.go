package app

import (
	"reflect"
	"testing"
)

func recorded() (*Lifecycle, *[]string) {
	var got []string
	rec := func(n string) func() { return func() { got = append(got, n) } }
	return &Lifecycle{
		hide: rec("hide"), hideTerms: rec("hideTerms"), endTerms: rec("endTerms"), stopWatch: rec("stopWatch"),
		flush: rec("flush"), show: rec("show"), recordSize: rec("recordSize"),
	}, &got
}

func TestLifecycleCloseHides(t *testing.T) {
	l, got := recorded()
	l.Close(func() { *got = append(*got, "cancel") })
	want := []string{"cancel", "hide", "hideTerms", "recordSize", "flush"}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("order = %v, want %v", *got, want)
	}
}

func TestLifecycleCloseWhileQuitting(t *testing.T) {
	l, got := recorded()
	if !l.BeginQuit() {
		t.Fatal("BeginQuit must return true")
	}
	l.Close(func() { *got = append(*got, "cancel") })
	if len(*got) != 0 {
		t.Errorf("calls = %v, want none", *got)
	}
}

func TestLifecycleRealClose(t *testing.T) {
	l, got := recorded()
	l.realClose = true
	l.Close(func() { *got = append(*got, "cancel") })
	if want := []string{"flush"}; !reflect.DeepEqual(*got, want) {
		t.Errorf("calls = %v, want %v", *got, want)
	}
}

func TestLifecycleShutdownOrder(t *testing.T) {
	l, got := recorded()
	l.Shutdown()
	want := []string{"endTerms", "stopWatch", "flush"}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("order = %v, want %v", *got, want)
	}
}

func TestLifecycleNilFields(t *testing.T) {
	l := &Lifecycle{}
	l.Close(nil)
	l.Shutdown()
	if !l.BeginQuit() {
		t.Error("BeginQuit must return true")
	}
	l.Close(nil)
}
