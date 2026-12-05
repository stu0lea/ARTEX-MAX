package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func validInteractshDeployRequest() interactshDeployRequest {
	return interactshDeployRequest{
		SSHHost:     "203.0.113.10",
		SSHUser:     "artex-deploy",
		SSHPassword: "test-password",
		Domain:      "oast.example.com",
		PublicIP:    "203.0.113.10",
	}
}

func TestInteractshDeployNormalize(t *testing.T) {
	t.Run("valid defaults", func(t *testing.T) {
		req := validInteractshDeployRequest()
		if err := req.normalize(true); err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if req.SSHPort != 22 {
			t.Fatalf("SSH port = %d, want 22", req.SSHPort)
		}
		if req.RemoteDir != interactshDefaultDir {
			t.Fatalf("remote dir = %q, want %q", req.RemoteDir, interactshDefaultDir)
		}
		if req.Image != interactshDefaultImage {
			t.Fatalf("image = %q, want %q", req.Image, interactshDefaultImage)
		}
		if req.BindIP != "0.0.0.0" {
			t.Fatalf("bind IP = %q, want 0.0.0.0", req.BindIP)
		}
		if !interactshTokenRE.MatchString(req.Token) {
			t.Fatalf("generated token %q is invalid", req.Token)
		}
	})

	tests := []struct {
		name   string
		mutate func(*interactshDeployRequest)
		want   string
	}{
		{
			name: "missing auth",
			mutate: func(r *interactshDeployRequest) {
				r.SSHPassword = ""
			},
			want: "SSH 密码或私钥",
		},
		{
			name: "invalid host",
			mutate: func(r *interactshDeployRequest) {
				r.SSHHost = "-oProxyCommand=id"
			},
			want: "SSH 地址格式",
		},
		{
			name: "private public ip",
			mutate: func(r *interactshDeployRequest) {
				r.PublicIP = "10.0.0.8"
			},
			want: "公网 IP",
		},
		{
			name: "invalid domain",
			mutate: func(r *interactshDeployRequest) {
				r.Domain = "bad_domain"
			},
			want: "域名格式",
		},
		{
			name: "token injection",
			mutate: func(r *interactshDeployRequest) {
				r.Token = "abcdefgh\nINTERACTSH_PUBLIC_IP=127.0.0.1"
			},
			want: "Token",
		},
		{
			name: "directory traversal",
			mutate: func(r *interactshDeployRequest) {
				r.RemoteDir = "deploy/../etc"
			},
			want: "..",
		},
		{
			name: "invalid image",
			mutate: func(r *interactshDeployRequest) {
				r.Image = "image name"
			},
			want: "镜像",
		},
		{
			name: "invalid bind ip",
			mutate: func(r *interactshDeployRequest) {
				r.BindIP = "not-an-ip"
			},
			want: "绑定 IP",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validInteractshDeployRequest()
			tt.mutate(&req)
			err := req.normalize(true)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("normalize error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestInteractshNormalizeSSHOnly(t *testing.T) {
	req := interactshDeployRequest{
		SSHHost:     "oast.example.com",
		SSHUser:     "deploy",
		SSHPassword: "test-password",
	}
	if err := req.normalize(false); err != nil {
		t.Fatalf("normalize SSH-only request: %v", err)
	}
	if req.SSHPort != 22 {
		t.Fatalf("SSH port = %d, want 22", req.SSHPort)
	}
	if req.RemoteDir != "" || req.PublicIP != "" {
		t.Fatalf("SSH-only request unexpectedly normalized deploy fields: %+v", req)
	}
}

func TestInteractshEnvFileNoInjection(t *testing.T) {
	req := validInteractshDeployRequest()
	req.Token = "abcdefgh12345678"
	req.Image = "registry.example.com/project/interactsh:v1.4.1"
	req.BindIP = "192.0.2.10"
	req.RemoteDir = "artex-interactsh"
	req.SkipACME = true
	req.HTTPSPort = 65443
	req.HTTPPort = 8080
	if err := req.normalize(true); err != nil {
		t.Fatalf("normalize: %v", err)
	}

	env := string(interactshEnvFile(&req))
	for _, want := range []string{
		"INTERACTSH_DOMAIN=oast.example.com\n",
		"INTERACTSH_PUBLIC_IP=203.0.113.10\n",
		"INTERACTSH_TOKEN=abcdefgh12345678\n",
		"INTERACTSH_SKIP_ACME=true\n",
		"INTERACTSH_BIND_IP=192.0.2.10\n",
		"INTERACTSH_HTTPS_PORT=65443\n",
		"INTERACTSH_HTTP_PORT=8080\n",
	} {
		if !strings.Contains(env, want) {
			t.Fatalf("env file missing %q:\n%s", want, env)
		}
	}
	if strings.Count(env, "INTERACTSH_") != 9 {
		t.Fatalf("unexpected extra Interactsh variables:\n%s", env)
	}
}

func TestEmbeddedInteractshComposeMatchesRootFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", interactshComposeName))
	if err != nil {
		t.Fatalf("read compose file: %v", err)
	}
	disk := strings.ReplaceAll(string(data), "\r\n", "\n")
	embedded := strings.ReplaceAll(interactshComposeYAML, "\r\n", "\n")
	if disk != embedded {
		t.Fatal("embedded Compose YAML differs from docker-compose.interactsh.yml")
	}
}

func TestInteractshSSHFingerprintFormat(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	publicKey, err := ssh.NewPublicKey(privateKey.Public())
	if err != nil {
		t.Fatalf("create SSH public key: %v", err)
	}
	fingerprint := interactshSSHFingerprint(publicKey)
	if !strings.HasPrefix(fingerprint, "SHA256:") {
		t.Fatalf("fingerprint = %q, want SHA256 prefix", fingerprint)
	}
	if len(strings.TrimPrefix(fingerprint, "SHA256:")) != 43 {
		t.Fatalf("fingerprint = %q, want a 32-byte SHA256 value", fingerprint)
	}
}

func TestInteractshDeployParamsPersistNonSecrets(t *testing.T) {
	req := validInteractshDeployRequest()
	req.SSHPrivateKey = "-----BEGIN OPENSSH PRIVATE KEY-----\ntest\n-----END OPENSSH PRIVATE KEY-----"
	req.SSHPassphrase = "key-passphrase"
	req.SSHAuthMode = "key"
	req.SSHPort = 2222
	req.RemoteDir = "oast/deploy"
	req.SkipACME = true
	if err := req.normalize(true); err != nil {
		t.Fatalf("normalize: %v", err)
	}

	params := interactshDeployParams{}.fromRequest(&req)
	if params.SSHHost != req.SSHHost || params.SSHPort != 2222 || params.SSHAuthMode != "key" {
		t.Fatalf("unexpected params: %+v", params)
	}
	if params.RemoteDir != "oast/deploy" || !params.SkipACME {
		t.Fatalf("deploy options not preserved: %+v", params)
	}

	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, secret := range []string{req.SSHPassword, "BEGIN OPENSSH PRIVATE KEY", req.SSHPassphrase} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("persisted params leaked SSH secret %q: %s", secret, raw)
		}
	}
}

func TestInteractshDeployParamsNormalizeDefaults(t *testing.T) {
	params := interactshDeployParams{SSHPort: 70000, SSHAuthMode: "invalid"}
	params.normalize()
	if params.SSHPort != 22 {
		t.Fatalf("port = %d, want 22", params.SSHPort)
	}
	if params.SSHAuthMode != "password" {
		t.Fatalf("auth mode = %q, want password", params.SSHAuthMode)
	}
	if params.RemoteDir != interactshDefaultDir {
		t.Fatalf("remote dir = %q, want %q", params.RemoteDir, interactshDefaultDir)
	}
	if params.BindIP != "0.0.0.0" {
		t.Fatalf("bind IP = %q, want 0.0.0.0", params.BindIP)
	}
}

func TestInteractshControlURL(t *testing.T) {
	tests := []struct {
		name string
		req  interactshDeployRequest
		want string
	}{
		{"https default port omitted", interactshDeployRequest{Domain: "oast.example.com", HTTPSPort: 443}, "https://oast.example.com"},
		{"https custom port kept", interactshDeployRequest{Domain: "oast.example.com", HTTPSPort: 65443}, "https://oast.example.com:65443"},
		{"https port defaults to zero", interactshDeployRequest{Domain: "oast.example.com"}, "https://oast.example.com"},
		{"http default port omitted", interactshDeployRequest{Domain: "oast.example.com", SkipACME: true, HTTPPort: 80}, "http://oast.example.com"},
		{"http custom port kept", interactshDeployRequest{Domain: "oast.example.com", SkipACME: true, HTTPPort: 8080}, "http://oast.example.com:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := interactshControlURL(&tt.req); got != tt.want {
				t.Fatalf("url = %q, want %q", got, tt.want)
			}
		})
	}
}
