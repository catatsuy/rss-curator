package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkDeliveryStream(t *testing.T) {
	for _, reply := range []string{"posted\ncontinue\n", "failed\n"} {
		var out strings.Builder
		post, checkpoint := deliveryStream(strings.NewReader(reply), &out)
		payload := "https://example.com/article/" + "\n"
		err := post("article-id", "link\n"+payload)
		if (err != nil) != (reply == "failed\n") {
			t.Fatal("リンク投稿の応答が不正", err)
		}
		if err == nil {
			if err := checkpoint(); err != nil {
				t.Fatal(err)
			}
		}
		want := "link article-id " + base64.StdEncoding.EncodeToString([]byte(payload)) + "\n"
		if !strings.HasPrefix(out.String(), want) {
			t.Fatalf("unexpected event: %q", out.String())
		}
	}
}

func TestShellMarkdownDelivery(t *testing.T) {
	script, err := os.ReadFile("scripts/run.sh")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(script), "post_article() {")
	end := strings.Index(string(script)[start:], "\nwhile IFS=") + start
	for _, tc := range []struct {
		name    string
		event   string
		payload string
	}{
		{"link", "link test", "https://example.com/article/\n"},
		{"article", "ready test", "# 記事\n\n原文URL: https://example.com/article/\n\n- 要点\n"},
	} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%v", tc.name, fail), func(t *testing.T) {
				dir := t.TempDir()
				mock := "#!/usr/bin/env bash\nprintf '%s\\n' \"$@\" > \"$TEST_ARGS\"\ncat > \"$TEST_BODY\"\n"
				if fail {
					mock += "exit 1\n"
				}
				if err := os.WriteFile(filepath.Join(dir, "notify_slack"), []byte(mock), 0700); err != nil {
					t.Fatal(err)
				}
				output := filepath.Join(dir, "output")
				if err := os.MkdirAll(filepath.Join(output, "pending"), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(output, "pending", "test.md"), []byte(tc.payload), 0600); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("bash", "-c", "set -euo pipefail\n"+string(script)[start:end]+"\npost_article")
				cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "event="+tc.event, "id=test", "link_payload="+base64.StdEncoding.EncodeToString([]byte(tc.payload)), "output="+output, "TEST_ARGS="+filepath.Join(dir, "args"), "TEST_BODY="+filepath.Join(dir, "body"))
				if b, err := cmd.CombinedOutput(); (err != nil) != fail {
					t.Fatalf("投稿結果が不正: %s %v", b, err)
				}
				body, err := os.ReadFile(filepath.Join(dir, "body"))
				if err != nil || string(body) != tc.payload {
					t.Fatal("投稿本文が不正", string(body), err)
				}
				args, err := os.ReadFile(filepath.Join(dir, "args"))
				if err != nil || string(args) != "-c\n/dev/null\n-markdown\n" {
					t.Fatal("Markdownメッセージ投稿ではありません", string(args), err)
				}
			})
		}
	}
}
