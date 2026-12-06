// caibao-relay：VPS 上的 Claude 专用中转，和 caibao 本地 Agent 配对。
//
// 协议（TLS 1.3，自签证书，客户端按证书 SHA-256 指纹校验）：
//
//	客户端 → CAIBAO/1 <token> <host:port>\n
//	服务端 → OK\n           之后双向原样转发字节
//	服务端 → ERR <原因>\n   然后关闭
//
// token 不对或首行格式不对直接断开，不回任何内容。目标域名在 VPS 上解析，
// 拒绝回环/内网/本机地址，避免被用来访问 VPS 内部服务。出站走系统默认路由（eth0 直连）。
//
//	caibao-relay -config /etc/caibao-relay/config.json          运行
//	caibao-relay -config ... -gen-cert                          生成自签证书并打印指纹
//	caibao-relay -config ... -fingerprint                       打印当前证书指纹
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type config struct {
	Listen      string `json:"listen"`       // 例如 ":8444"
	TokenSHA256 string `json:"token_sha256"` // 客户端 token 的 SHA-256（hex），服务器不保存明文
	// TokenSHA256List 是另外放行的客户端 token 的 SHA-256（hex）：每台客户端可以各用一个，
	// 撤掉某一台只删它那一项，不影响主 token 和别的客户端。可选。
	TokenSHA256List []string `json:"token_sha256_list,omitempty"`
	Cert            string   `json:"cert"`
	Key             string   `json:"key"`
	Allow           []string `json:"allow"` // 允许的域名后缀；空表示不限制（仍然拒绝内网地址）
}

const (
	handshakeTimeout = 10 * time.Second
	dialTimeout      = 10 * time.Second
	maxFirstLine     = 512
)

var (
	cfg         config
	tokenHashes [][]byte
	selfIPs     = map[string]bool{}
)

func main() {
	path := flag.String("config", "/etc/caibao-relay/config.json", "配置文件")
	genCert := flag.Bool("gen-cert", false, "生成自签证书（已存在则不覆盖）并打印指纹")
	printFP := flag.Bool("fingerprint", false, "打印证书指纹")
	flag.Parse()
	log.SetFlags(0)

	b, err := os.ReadFile(*path)
	if err != nil {
		log.Fatalf("读配置：%v", err)
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		log.Fatalf("解析配置：%v", err)
	}
	if *genCert {
		if err := generateCert(cfg.Cert, cfg.Key); err != nil {
			log.Fatal(err)
		}
	}
	if *genCert || *printFP {
		fp, err := certFingerprint(cfg.Cert)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(fp)
		return
	}

	if tokenHashes, err = parseTokenHashes(cfg); err != nil {
		log.Fatal(err)
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok {
				selfIPs[ipn.IP.String()] = true
			}
		}
	}
	cert, err := tls.LoadX509KeyPair(cfg.Cert, cfg.Key)
	if err != nil {
		log.Fatalf("加载证书：%v", err)
	}
	ln, err := tls.Listen("tcp", cfg.Listen, &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	})
	if err != nil {
		log.Fatalf("监听 %s：%v", cfg.Listen, err)
	}
	log.Printf("caibao-relay 监听 %s，允许域名：%v", cfg.Listen, cfg.Allow)
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Printf("accept：%v", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		go handle(c)
	}
}

func handle(c net.Conn) {
	defer c.Close()
	remote := c.RemoteAddr().String()
	c.SetDeadline(time.Now().Add(handshakeTimeout))
	if err := c.(*tls.Conn).Handshake(); err != nil {
		return
	}
	line, err := readLine(c)
	if err != nil {
		return
	}
	f := strings.Fields(line)
	if len(f) != 3 || f[0] != "CAIBAO/1" {
		log.Printf("%s 首行格式不对，断开", remote)
		return
	}
	if !tokenOK(f[1]) {
		log.Printf("%s token 不对，断开", remote)
		return
	}
	target := f[2]
	t0 := time.Now()
	up, ip, err := dialTarget(target)
	if err != nil {
		log.Printf("%s → %s 拒绝：%v", remote, target, err)
		fmt.Fprintf(c, "ERR %s\n", strings.ReplaceAll(err.Error(), "\n", " "))
		return
	}
	defer up.Close()
	if _, err := io.WriteString(c, "OK\n"); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	sent, recv := splice(c, up)
	log.Printf("%s → %s (%s) 上行 %d 下行 %d 用时 %v", remote, target, ip, sent, recv, time.Since(t0).Round(time.Millisecond))
}

// 逐字节读到 \n，不多读（OK 之后的数据属于隧道）
func readLine(r io.Reader) (string, error) {
	var b [1]byte
	var sb strings.Builder
	for sb.Len() < maxFirstLine {
		if _, err := r.Read(b[:]); err != nil {
			return "", err
		}
		if b[0] == '\n' {
			return strings.TrimRight(sb.String(), "\r"), nil
		}
		sb.WriteByte(b[0])
	}
	return "", errors.New("首行太长")
}

func dialTarget(target string) (net.Conn, string, error) {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return nil, "", errors.New("目标格式不对")
	}
	if p, err := strconv.Atoi(portStr); err != nil || p < 1 || p > 65535 {
		return nil, "", errors.New("端口不对")
	}
	if !allowed(host) {
		return nil, "", errors.New("域名不在允许列表")
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		cancel()
		if err != nil {
			return nil, "", fmt.Errorf("解析失败：%v", err)
		}
		for _, a := range addrs {
			ips = append(ips, a.IP)
		}
	}
	var lastErr error = errors.New("目标地址都不允许访问")
	d := net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		addr := net.JoinHostPort(ip.String(), portStr)
		c, err := d.Dial("tcp", addr)
		if err == nil {
			return c, ip.String(), nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

func allowed(host string) bool {
	if len(cfg.Allow) == 0 {
		return true
	}
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	for _, a := range cfg.Allow {
		a = strings.ToLower(strings.TrimPrefix(a, "."))
		if h == a || strings.HasSuffix(h, "."+a) {
			return true
		}
	}
	return false
}

var blockedNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, s := range []string{"100.64.0.0/10", "198.18.0.0/15", "192.0.0.0/24", "240.0.0.0/4", "64:ff9b::/96"} {
		_, n, _ := net.ParseCIDR(s)
		out = append(out, n)
	}
	return out
}()

func publicIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() || selfIPs[ip.String()] {
		return false
	}
	for _, n := range blockedNets {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}

// 双向转发，一边读完就半关闭另一边的写端，两边都结束后返回
func splice(a, b net.Conn) (aToB, bToA int64) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		aToB, _ = io.Copy(b, a)
		closeWrite(b)
	}()
	bToA, _ = io.Copy(a, b)
	closeWrite(a)
	wg.Wait()
	return
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		cw.CloseWrite()
	} else {
		c.Close()
	}
}

func generateCert(certPath, keyPath string) error {
	if _, err := os.Stat(certPath); err == nil {
		return nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "caibao-relay"},
		DNSNames:     []string{"caibao-relay"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

func certFingerprint(certPath string) (string, error) {
	b, err := os.ReadFile(certPath)
	if err != nil {
		return "", err
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		return "", errors.New("证书不是 PEM 格式")
	}
	sum := sha256.Sum256(blk.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

// parseTokenHashes 解析主 token 和另外放行的 token 的哈希：都必须是 64 位 hex，主 token 必须有。
func parseTokenHashes(c config) ([][]byte, error) {
	var out [][]byte
	for i, h := range append([]string{c.TokenSHA256}, c.TokenSHA256List...) {
		b, err := hex.DecodeString(h)
		if err != nil || len(b) != sha256.Size {
			if i == 0 {
				return nil, fmt.Errorf("token_sha256 必须是 64 位 hex")
			}
			return nil, fmt.Errorf("token_sha256_list 第 %d 项必须是 64 位 hex", i)
		}
		out = append(out, b)
	}
	return out, nil
}

// tokenOK 报告 token 是否和任意一个放行的哈希一致（逐个做常数时间比较，不提前返回）。
func tokenOK(token string) bool {
	sum := sha256.Sum256([]byte(token))
	ok := 0
	for _, h := range tokenHashes {
		ok |= subtle.ConstantTimeCompare(sum[:], h)
	}
	return ok == 1
}
