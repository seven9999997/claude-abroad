package main

import (
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// 假上游：按 DNS-over-TCP 收查询，回一条 A 记录 10.1.2.3；answerLimit>0 时回答这么多个后断开
func fakeDNSUpstream(t *testing.T, answerLimit int) (func(string) (net.Conn, error), *atomic.Int32) {
	var dials atomic.Int32
	return func(string) (net.Conn, error) {
		dials.Add(1)
		client, server := net.Pipe()
		go func() {
			defer server.Close()
			for n := 0; answerLimit == 0 || n < answerLimit; n++ {
				q, err := readDNSMsg(server)
				if err != nil {
					return
				}
				_, _, end, ok := dnsQuestion(q)
				if !ok {
					t.Errorf("上游收到格式不对的查询")
					return
				}
				r := append([]byte(nil), q[:end]...)
				r[2] |= 0x80
				binary.BigEndian.PutUint16(r[6:], 1)
				clear(r[8:12])
				r = append(r, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 10, 1, 2, 3)
				if writeDNSMsg(server, r) != nil {
					return
				}
			}
		}()
		return client, nil
	}, &dials
}

func testQuery(id uint16, name string) []byte {
	q := []byte{byte(id >> 8), byte(id), 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range strings.Split(name, ".") {
		q = append(append(q, byte(len(l))), l...)
	}
	return append(q, 0, 0, 1, 0, 1)
}

func TestDNSForwarderConcurrentIDs(t *testing.T) {
	cfg = &config{}
	dial, dials := fakeDNSUpstream(t, 0)
	f := &dnsForwarder{a: &agent{}, dial: dial}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id uint16) {
			defer wg.Done()
			// 客户端 ID 故意重复，转发时要改写成不冲突的
			resp := f.answer(testQuery(id%5, "api.anthropic.com"))
			if resp == nil || binary.BigEndian.Uint16(resp) != id%5 || resp[3]&0x0f != 0 {
				t.Errorf("查询 %d 应答不对：%v", id, resp)
			}
		}(uint16(i))
	}
	wg.Wait()
	if n := dials.Load(); n != 1 {
		t.Errorf("应该复用一条上游连接，实际连了 %d 次", n)
	}
}

func TestDNSForwarderReconnects(t *testing.T) {
	cfg = &config{}
	dial, dials := fakeDNSUpstream(t, 1) // 每条连接只答一次就断
	f := &dnsForwarder{a: &agent{}, dial: dial}
	for i := 0; i < 3; i++ {
		if resp := f.answer(testQuery(uint16(i), "claude.ai")); resp == nil || resp[3]&0x0f != 0 {
			t.Fatalf("第 %d 次查询失败：%v", i, resp)
		}
	}
	if n := dials.Load(); n < 2 {
		t.Errorf("上游断开后应该重连，实际只连了 %d 次", n)
	}
}

func TestDNSUDPEndToEnd(t *testing.T) {
	cfg = &config{}
	dial, _ := fakeDNSUpstream(t, 0)
	f := &dnsForwarder{a: &agent{}, dial: dial}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go f.serveUDP(pc)
	ips, err := dnsProbe(pc.LocalAddr().String(), "api.anthropic.com")
	if err != nil || len(ips) != 1 || ips[0] != "10.1.2.3" {
		t.Fatalf("dnsProbe = %v, %v", ips, err)
	}
}

func TestDNSReplyAndUDPLimit(t *testing.T) {
	q := testQuery(7, "claude.com")
	r := dnsReply(q, 2, false)
	if len(r) != len(q) || r[2]&0x80 == 0 || r[3]&0x0f != 2 || binary.BigEndian.Uint16(r[4:]) != 1 {
		t.Errorf("SERVFAIL 应答不对：%v", r)
	}
	if n := udpLimit(q); n != 512 {
		t.Errorf("没有 EDNS 时应该是 512，实际 %d", n)
	}
	edns := append(append([]byte(nil), q...), 0, 0, 41, 0x10, 0x00, 0, 0, 0, 0, 0, 0)
	binary.BigEndian.PutUint16(edns[10:], 1)
	if n := udpLimit(edns); n != 4096 {
		t.Errorf("EDNS 4096 应该是 4096，实际 %d", n)
	}
	if tc := dnsReply(q, 0, true); tc[2]&0x02 == 0 {
		t.Errorf("截断标记没设上")
	}
}

func TestValidDomain(t *testing.T) {
	for d, want := range map[string]bool{"anthropic.com": true, "a-b.c1": true, "": false, ".x.com": false, "x.com'; rm": false} {
		if validDomain(d) != want {
			t.Errorf("validDomain(%q) 应该是 %v", d, want)
		}
	}
}
