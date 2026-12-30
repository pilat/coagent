//go:build integration && linux

package environment

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pilat/coagent/internal/config"
)

func TestBoxImages_InARealBox(t *testing.T) {
	for _, test := range []struct {
		name           string
		toolDir        string
		missingProfile bool
	}{
		{name: "missing profile directory", toolDir: "/opt/tool/bin", missingProfile: true},
		{name: "space and quote in PATH", toolDir: "/opt/tool dir's/bin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newEngineFixture(t)
			path := test.toolDir + ":/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
			body := "mkdir -p " + engineQuote(test.toolDir) + "\n" +
				"printf '#!/bin/sh\\nprintf image-tool\\n' >" + engineQuote(test.toolDir+"/coagent-image-tool") + "\n" +
				"chmod 755 " + engineQuote(test.toolDir+"/coagent-image-tool") + "\n" +
				"if [ -d /etc/profile.d ]; then mv /etc/profile.d /etc/profile.d.saved; fi\n"
			if !test.missingProfile {
				body += "mkdir -p /etc/profile.d\n"
			}
			body += "cat >/etc/profile <<'PROFILE'\n" +
				"PATH=/usr/bin:/bin\nexport PATH\n" +
				"for file in /etc/profile.d/*.sh; do\n    [ ! -r \"$file\" ] || . \"$file\"\ndone\nPROFILE\n"
			image := engineImage(t, f, path, body)
			first := f.start(t, "sleep 300")
			found := filepath.Join(f.folder, "found-tool")
			second := engineImageAgent(t, f, image, "bash -l -i -c "+engineQuote(
				"coagent-image-tool >"+engineQuote(found)+"; exec sleep 300"))
			require.Eventually(t, func() bool {
				data, err := os.ReadFile(found)
				return err == nil && string(data) == "image-tool"
			}, 10*time.Second, 20*time.Millisecond, "the agent's login shell did not find the image's tool")
			ref := f.ref()
			ref.Image = image
			b, err := f.service.projectBox(ref)
			require.NoError(t, err)
			assert.Equal(t, "true", f.docker(t, "inspect", "--format", "{{.State.Running}}", f.box.containerID))
			assert.Equal(t, "true", f.docker(t, "inspect", "--format", "{{.State.Running}}", b.containerID))
			f.shell(t, "printf shared-home >\"$HOME/shared\"")
			assert.Equal(t, "shared-home", f.docker(t, "exec", "--user", engineUser(), b.containerID,
				"sh", "-c", "cat \"$HOME/shared\""))
			first.Kill()
			engineDone(t, first)
			assert.Equal(t, "true", f.docker(t, "inspect", "--format", "{{.State.Running}}", b.containerID))
			second.Kill()
			engineDone(t, second)
			require.NoError(t, f.service.RemoveBox(t.Context(), ref, false))
			require.NoError(t, f.service.RemoveBox(t.Context(), f.ref(), true))
			assert.Empty(t, f.docker(t, "volume", "ls", "--quiet", "--filter", boxHomeFilter(f.box.home)))
		})
	}
}

func TestBoxImages_ASetprivWithoutReuidIsRefused(t *testing.T) {
	f := newEngineFixture(t)
	body := "mkdir -p /opt/tool/bin\ncat >/opt/tool/bin/setpriv <<'SETPRIV'\n" +
		"#!/bin/sh\ncase ${1-} in --reuid) exit 1 ;; esac\nexec /usr/bin/setpriv \"$@\"\nSETPRIV\n" +
		"chmod 755 /opt/tool/bin/setpriv\n"
	image := engineImage(t, f, "/opt/tool/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", body)
	ref := f.ref()
	ref.Image = image
	err := f.service.CreateBox(t.Context(), ref)
	require.ErrorContains(t, err, "setpriv cannot change the user")
	require.ErrorContains(t, err, "use an image with util-linux installed")
	boxes, err := f.service.ListBoxes(t.Context())
	require.NoError(t, err)
	assert.Empty(t, boxes)
	assert.Empty(t, f.docker(t, "ps", "--all", "--quiet", "--filter", boxHomeFilter(f.box.home),
		"--filter", "name=^"+boxName(f.box.home, ref.ProjectID, image)+"$"))
	require.NoError(t, f.service.RemoveBox(t.Context(), ref, true))
}

func engineImage(t *testing.T, f *engineFixture, path, script string) string {
	t.Helper()
	image := f.box.name + "-image:fixture"
	source := f.docker(t, "create", "--pull=never", "--name", f.box.name+"-image-source",
		"--label", boxHomeLabel+"="+f.box.home, "--network=none", "--entrypoint=sh",
		config.BoxConfig{}.ImageName(), "-ec", script)
	made := false
	t.Cleanup(func() {
		filter := boxHomeFilter(f.box.home)
		for id := range strings.FieldsSeq(f.docker(t, "ps", "--all", "--quiet", "--filter", filter)) {
			f.docker(t, "rm", "--force", id)
		}
		for name := range strings.FieldsSeq(f.docker(t, "volume", "ls", "--quiet", "--filter", filter)) {
			f.docker(t, "volume", "rm", name)
		}
		if made {
			f.docker(t, "image", "rm", image)
		}
		assert.Empty(t, f.docker(t, "ps", "--all", "--quiet", "--filter", filter))
		assert.Empty(t, f.docker(t, "volume", "ls", "--quiet", "--filter", filter))
		assert.Empty(t, f.docker(t, "image", "ls", "--quiet", "--filter", "reference="+image))
	})
	f.docker(t, "start", "--attach", source)
	f.docker(t, "commit", "--change", "ENV PATH="+strconv.Quote(path), source, image)
	made = true
	return image
}

func engineImageAgent(t *testing.T, f *engineFixture, image, script string) Agent {
	t.Helper()
	tree := fTree(f)
	tree.Image = image
	a := f.service.StartAgent(tree, "sh:"+script)
	t.Cleanup(func() {
		a.Kill()
		engineDone(t, a)
	})
	select {
	case <-a.Started():
	case <-a.Done():
		t.Fatalf("box agent ended before launch: %v", a.Err())
	case <-time.After(30 * time.Second):
		t.Fatal("box agent did not launch")
	}
	return a
}
