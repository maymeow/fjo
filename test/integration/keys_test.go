//go:build integration

package integration_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maymeow/fjo/internal/api"
	"github.com/maymeow/fjo/internal/fjoerr"
)

func generatedPublicKey(t *testing.T) string {
	t.Helper()
	key, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	name := []byte("ssh-ed25519")
	wire := make([]byte, 4+len(name)+4+len(key))
	binary.BigEndian.PutUint32(wire, uint32(len(name)))
	copy(wire[4:], name)
	binary.BigEndian.PutUint32(wire[4+len(name):], uint32(len(key)))
	copy(wire[8+len(name):], key)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(wire)
}

func TestKeysAgainstForgejo(t *testing.T) {
	inst := configured(t)
	c, err := api.New(api.Options{BaseURL: apiURL(inst.url), Token: inst.token})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	me, err := c.CurrentUser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprint(time.Now().UnixNano())
	public, private := "fjo-keys-pub-"+suffix, "fjo-keys-priv-"+suffix
	for _, item := range []struct {
		name    string
		private bool
	}{{public, false}, {private, true}} {
		_, err := c.CreateRepository(ctx, "", api.CreateRepoOptions{Name: item.name, Private: &item.private})
		if err != nil {
			t.Fatal(err)
		}
		name := item.name
		t.Cleanup(func() {
			if err := c.DeleteRepository(context.Background(), me.Login, name); err != nil {
				t.Logf("cleanup repo: %v", err)
			}
		})
	}
	r, env := envRunner(t, inst)
	run := func(input string, want fjoerr.ExitCode, args ...string) result {
		t.Helper()
		res := r.run(env, input, args...)
		if res.code != want {
			t.Fatalf("%v: exit %d want %d, stdout %q stderr %q", args, res.code, want, res.stdout, res.stderr)
		}
		return res
	}
	userKey := generatedPublicKey(t)
	run(userKey, fjoerr.ExitOK, "ssh-key", "add", "--title", "fjo-user-"+suffix)
	t.Cleanup(func() {
		keys, _ := c.ListUserKeys(context.Background(), 0)
		for _, k := range keys {
			if k.Title == "fjo-user-"+suffix {
				_ = c.DeleteUserKey(context.Background(), k.ID)
			}
		}
	})
	duplicate := run(userKey, fjoerr.ExitConflict, "ssh-key", "add", "--title", "duplicate-"+suffix)
	if !strings.Contains(strings.ToLower(duplicate.stderr), "key") {
		t.Errorf("duplicate message: %q", duplicate.stderr)
	}
	res := run("", fjoerr.ExitOK, "ssh-key", "list", "--limit", "1000", "--json", "databaseId,title")
	var listed []struct {
		ID    int64  `json:"databaseId"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &listed); err != nil {
		t.Fatal(err)
	}
	var userID int64
	for _, k := range listed {
		if k.Title == "fjo-user-"+suffix {
			userID = k.ID
		}
	}
	if userID == 0 {
		t.Fatal("added user key missing from list")
	}
	run("", fjoerr.ExitOK, "ssh-key", "delete", strconv.FormatInt(userID, 10), "--yes")
	run("", fjoerr.ExitNotFound, "ssh-key", "delete", strconv.FormatInt(userID, 10), "--yes")
	full := me.Login + "/" + public
	for _, write := range []bool{false, true} {
		key := generatedPublicKey(t)
		args := []string{"repo", "deploy-key", "add", "-R", full, "--title", "deploy-" + strconv.FormatBool(write)}
		if write {
			args = append(args, "--allow-write")
		}
		run(key, fjoerr.ExitOK, args...)
		duplicate := run(key, fjoerr.ExitConflict, args...)
		if !strings.Contains(strings.ToLower(duplicate.stderr), "key") {
			t.Errorf("duplicate deploy key message: %q", duplicate.stderr)
		}
		res := run("", fjoerr.ExitOK, "repo", "deploy-key", "list", "-R", full, "--json", "databaseId,title,readOnly")
		var keys []struct {
			ID       int64  `json:"databaseId"`
			Title    string `json:"title"`
			ReadOnly bool   `json:"readOnly"`
		}
		if err := json.Unmarshal([]byte(res.stdout), &keys); err != nil {
			t.Fatal(err)
		}
		if len(keys) != 1 || keys[0].ReadOnly == write {
			t.Fatalf("deploy list: %s", res.stdout)
		}
		id := strconv.FormatInt(keys[0].ID, 10)
		run("", fjoerr.ExitOK, "repo", "deploy-key", "delete", id, "-R", full, "--yes")
		run("", fjoerr.ExitNotFound, "repo", "deploy-key", "delete", id, "-R", full, "--yes")
	}
	outsider := "fjo-keys-out-" + suffix
	token := createAccount(t, inst, c, outsider, "Password-"+suffix)
	other, otherEnv := envRunnerToken(t, inst, token)
	for _, tc := range []struct {
		name string
		code fjoerr.ExitCode
	}{{public, fjoerr.ExitForbidden}, {private, fjoerr.ExitNotFound}} {
		key, err := c.CreateDeployKey(ctx, me.Login, tc.name, api.CreateDeployKeyOptions{Title: "protected", Key: generatedPublicKey(t), ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"list"},
			{"add", "--title", "outsider"},
			{"delete", strconv.FormatInt(key.ID, 10), "--yes"},
		} {
			command := append([]string{"repo", "deploy-key"}, args...)
			command = append(command, "-R", me.Login+"/"+tc.name)
			res := other.run(otherEnv, generatedPublicKey(t), command...)
			if res.code != tc.code {
				t.Errorf("outsider %s %s: exit %d want %d stderr %q", tc.name, args[0], res.code, tc.code, res.stderr)
			}
		}
		keys, err := c.ListDeployKeys(ctx, me.Login, tc.name, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(keys) != 1 || keys[0].ID != key.ID {
			t.Errorf("outsider deleted key from %s: %+v", tc.name, keys)
		}
	}
}
