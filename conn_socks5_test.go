package socks5

import (
	"errors"
	"net"
	"testing"
)

// TestSocks5Conn_UDPAdvertisedPortInvalid 验证 UDPAdvertisedPort <= 0 时返回 RepCmdNotSupported。
func TestSocks5Conn_UDPAdvertisedPortInvalid(t *testing.T) {
	cases := []struct {
		name string
		cfg  ConnCfg
	}{
		{
			name: "zero port and empty ip",
			cfg:  ConnCfg{UDPAdvertisedIP: "", UDPAdvertisedPort: 0},
		},
		{
			name: "zero port with non-empty ip",
			cfg:  ConnCfg{UDPAdvertisedIP: "127.0.0.1", UDPAdvertisedPort: 0},
		},
		{
			name: "negative port",
			cfg:  ConnCfg{UDPAdvertisedIP: "127.0.0.1", UDPAdvertisedPort: -1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()

			errCh := make(chan error, 1)
			go func() {
				serverConn, acceptErr := ln.Accept()
				if acceptErr != nil {
					errCh <- acceptErr
					return
				}
				c := NewConn(serverConn, tc.cfg)
				errCh <- c.Handle()
			}()

			clientConn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer clientConn.Close()

			// 1. 认证方法协商（无需认证）
			if _, err := clientConn.Write(NewMethodSelectReq([]byte{MethodNone}).ToBytes()); err != nil {
				t.Fatal(err)
			}
			mReply, err := NewMethodSelectReplyFrom(clientConn)
			if err != nil {
				t.Fatal(err)
			}
			if mReply.Method != MethodNone {
				t.Fatalf("expected MethodNone, got %d", mReply.Method)
			}

			// 2. 发送 UDP ASSOCIATE 请求
			dstAddr, err := NewAddrByteFromString("0.0.0.0:0")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := clientConn.Write(NewRequest(CmdUDP, dstAddr).ToBytes()); err != nil {
				t.Fatal(err)
			}

			reply, err := NewReplyFrom(clientConn)
			if err != nil {
				t.Fatal(err)
			}
			if reply.Ver != VerSocks5 {
				t.Fatalf("expected VerSocks5, got %d", reply.Ver)
			}
			if reply.Rep != RepCmdNotSupported {
				t.Fatalf("expected RepCmdNotSupported (0x07), got 0x%02x", reply.Rep)
			}

			handleErr := <-errCh
			if !errors.Is(handleErr, ErrCmdNotSupport) {
				t.Fatalf("expected ErrCmdNotSupport, got %v", handleErr)
			}
		})
	}
}

// TestSocks5Conn_UDPAdvertisedPortValid 验证 UDPAdvertisedPort > 0 时正常返回广播地址。
func TestSocks5Conn_UDPAdvertisedPortValid(t *testing.T) {
	cases := []struct {
		name     string
		cfg      ConnCfg
		wantAddr string
	}{
		{
			name:     "empty ip falls back to local tcp ip",
			cfg:      ConnCfg{UDPAdvertisedIP: "", UDPAdvertisedPort: 1090},
			wantAddr: "127.0.0.1:1090",
		},
		{
			name:     "explicit advertised ip",
			cfg:      ConnCfg{UDPAdvertisedIP: "10.229.1.30", UDPAdvertisedPort: 1090},
			wantAddr: "10.229.1.30:1090",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()

			done := make(chan struct{})
			go func() {
				defer close(done)
				serverConn, acceptErr := ln.Accept()
				if acceptErr != nil {
					return
				}
				_ = NewConn(serverConn, tc.cfg).Handle()
			}()

			clientConn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}

			if _, err := clientConn.Write(NewMethodSelectReq([]byte{MethodNone}).ToBytes()); err != nil {
				t.Fatal(err)
			}
			if _, err := NewMethodSelectReplyFrom(clientConn); err != nil {
				t.Fatal(err)
			}

			dstAddr, err := NewAddrByteFromString("0.0.0.0:0")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := clientConn.Write(NewRequest(CmdUDP, dstAddr).ToBytes()); err != nil {
				t.Fatal(err)
			}

			reply, err := NewReplyFrom(clientConn)
			if err != nil {
				t.Fatal(err)
			}
			if reply.Rep != RepSuccess {
				t.Fatalf("expected RepSuccess, got 0x%02x", reply.Rep)
			}
			if got := reply.Address(); got != tc.wantAddr {
				t.Fatalf("expected advertised addr %s, got %s", tc.wantAddr, got)
			}

			clientConn.Close()
			<-done
		})
	}
}
