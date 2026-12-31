"""Exercise the Pages workflow with local Git repositories and a fake GitHub API."""

from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml


class Pages(unittest.TestCase):
    def test_publish(self):
        path = Path(__file__).parent / ".github/workflows/pages.yml"
        workflow = yaml.load(path.read_text(), Loader=yaml.BaseLoader)
        self.assertEqual(workflow["on"]["push"], {"branches": ["main"], "paths": ["docs/**"]})
        prepare, publish = workflow["jobs"]["publish"]["steps"]
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        root = Path(tmp.name)
        repo = root / "site.git"
        source = root / "source"
        output = root / "output"
        env = dict(PATH="/usr/bin:/bin", HOME=tmp.name, GIT_CONFIG_NOSYSTEM="1",
                   GIT_ALLOW_PROTOCOL="file", GITHUB_SERVER_URL=root.as_uri(),
                   GITHUB_REPOSITORY="site", GITHUB_OUTPUT=str(output))

        def git(*args, cwd=source):
            return subprocess.check_output(["git", *args], env=env, cwd=cwd, text=True).strip()

        git("init", "-q", "--bare", "-b", "main", str(repo), cwd=root)
        git("init", "-q", "-b", "main", str(source), cwd=root)
        git("config", "user.name", "Test")
        git("config", "user.email", "test@example.invalid")
        git("remote", "add", "origin", str(repo))
        (source / "CLAUDE.md").write_text("outside docs")
        (source / "AGENTS.md").symlink_to("CLAUDE.md")
        docs = source / "docs"
        docs.mkdir()
        (docs / ".nojekyll").touch()
        (docs / "index.html").write_text("v1")

        def commit():
            git("add", ".")
            git("commit", "-qm", "test")
            git("push", "-q", "origin", "main")

        commit()
        first = git("subtree", "split", "--quiet", "--prefix=docs", "HEAD")
        git("push", "-q", "origin", first + ":refs/heads/gh-pages")

        def run(valid=True, *, latest="missing", request=True):
            with tempfile.TemporaryDirectory(dir=root) as work:
                output.write_text("")
                result = subprocess.run(["bash", "-c", prepare["run"]], env=env, cwd=work)
                self.assertEqual(result.returncode == 0, valid)
                if not valid:
                    self.assertEqual(output.read_text(), "")
                    return
                site = output.read_text().strip().removeprefix("site=")
                stub = """
                sleep() { :; }
                gh() {
                    if [[ $1 == api && $2 == 'repos/site/pages/builds?per_page=1' ]]; then
                        case "$LATEST" in
                            missing) return 0 ;;
                            unavailable) return 1 ;;
                            stale) echo "previous built" ;;
                            *) echo "$SITE $LATEST" ;;
                        esac
                    else
                        printf "%s" "$*"
                    fi
                }
                """
                result = subprocess.run(["bash", "-c", stub + publish["run"]],
                                        env=dict(env, SITE=site, LATEST=latest), cwd=work,
                                        text=True, capture_output=True)
                expected = "api --silent --method POST repos/site/pages/builds" if request else ""
                self.assertEqual(result.stdout, expected)
                self.assertEqual(result.returncode == 0, latest != "unavailable")
                self.assertEqual(git("rev-parse", "gh-pages^{tree}", cwd=repo),
                                 git("rev-parse", "main:docs", cwd=repo))

        (docs / "index.html").write_text("v2")
        commit()
        run()
        updated = git("rev-parse", "gh-pages", cwd=repo)
        self.assertNotEqual(first, updated)
        for latest in ("queued", "building", "built", "errored", "stale", "unavailable"):
            with self.subTest(latest=latest):
                run(latest=latest, request=latest in ("errored", "stale"))
        self.assertEqual(git("rev-parse", "gh-pages", cwd=repo), updated)
        for name in ("index.html", ".nojekyll", ".github", "link"):
            with self.subTest(path=name):
                entry = docs / name
                if name == "link":
                    entry.symlink_to("../CLAUDE.md")
                else:
                    entry.unlink(missing_ok=True)
                    entry.mkdir()
                    (entry / "child").touch()
                commit()
                run(valid=False)
                self.assertEqual(git("rev-parse", "gh-pages", cwd=repo), updated)
                git("rm", "-qr", "docs/" + name)
                if name in ("index.html", ".nojekyll"):
                    git("restore", "--source=HEAD~", "--staged", "--worktree", "docs/" + name)


if __name__ == "__main__":
    unittest.main()
