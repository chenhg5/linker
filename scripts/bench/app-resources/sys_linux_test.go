package main

import (
	"os"
	"testing"
	"time"
)

func TestParseStat(t *testing.T) {
	p, ok := parseStat(7, "7 (a) b (c) S 3 7 7 0 -1 4194560 100 0 0 0 150 50 0 0 20 0 5 0 12345 1000000 256 18446744073709551615 1")
	if !ok || p.ppid != 3 || p.name != "a) b (c" || p.cpu != 2 || p.start != 12345 || p.rss != 256*float64(os.Getpagesize())/(1<<20) {
		t.Errorf("%v %+v", ok, p)
	}
	if _, ok := parseStat(7, "7 (x) Z 3 7 7 0 -1 4194560 100 0 0 0 150 50 0 0 20 0 5 0 12345 1000000 256 1"); ok {
		t.Error("a zombie counts")
	}
}

func TestMeasureSelf(t *testing.T) {
	m := &meter{root: os.Getpid(), before: map[int]bool{}, known: map[int]int64{}}
	s, err := m.measure(200*time.Millisecond, 100*time.Millisecond, func() error { return nil })
	if err != nil || s.Procs < 1 || s.Mem <= 0 || s.RSS < s.Mem || s.WebProcs != 0 {
		t.Errorf("%+v %v", s, err)
	}
}
