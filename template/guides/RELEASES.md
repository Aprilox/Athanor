# Versions with built files

Read it before you write or change a workflow that builds, and before the first version with files people download. A project that already builds and publishes keeps its way: correct only what is missing.

## Who builds

- **Several systems** (Windows, macOS, Linux): GitHub, each on its own machine, with the three workflows below. The systems are those the request, the `README` or the last release name; Windows alone when nothing says.
- **One system, and it is this computer's**, or a signing key that must stay here: build here and name the files in `.athanor/RELEASE.md` (`files: path, path`). Both can be mixed: Athanor puts them on the same release.
- Same names as the last release's, with the new number. For a first release: `Name-1.2.0-windows-x64.exe`, the system and the processor in the name.

## Three workflows, one job each

The commands are the project's own (`package.json`, `Makefile`, a script in the repository): the same here and on GitHub, so that what passes here passes there. The workflows only call them. Adapt the names, the systems and the set-up of the language (with its cache); use the current major version of each action.

`.github/workflows/build.yml`: tests, builds and tries the result on each system. The two others call it.

```yaml
name: Build
on:
  workflow_call:
permissions:
  contents: read
jobs:
  build:
    strategy:
      fail-fast: false
      matrix:
        include:
          - { os: windows-latest, name: windows-x64 }
          - { os: macos-latest, name: macos-arm64 }
          - { os: ubuntu-latest, name: linux-x64 }
    runs-on: ${{ matrix.os }}
    timeout-minutes: 45
    defaults:
      run:
        shell: bash
    steps:
      - uses: actions/checkout@v7
      - run: ./scripts/test.sh
      - run: ./scripts/build.sh
      - name: The built program starts
        run: ./scripts/smoke.sh
      - uses: actions/upload-artifact@v7
        with:
          name: ${{ matrix.name }}
          path: dist/*
          if-no-files-found: error
```

`.github/workflows/ci.yml`: at each push, so that a system that fails is known before any version.

```yaml
name: CI
on:
  push:
    branches: [main]
  pull_request:
permissions:
  contents: read
jobs:
  build:
    uses: ./.github/workflows/build.yml
```

`.github/workflows/release.yml`: on the tag Athanor places. The release is made once, at the end, when every system is built: never one job that publishes while another still builds.

```yaml
name: Release
on:
  push:
    tags: ["v*"]
permissions:
  contents: read
jobs:
  build:
    uses: ./.github/workflows/build.yml
  publish:
    needs: build
    runs-on: ubuntu-latest
    timeout-minutes: 20
    permissions:
      contents: write
    steps:
      - uses: actions/download-artifact@v8
        with:
          path: files
          merge-multiple: true
      - name: Checksums, then the release with every file
        env:
          GH_TOKEN: ${{ github.token }}
          GH_REPO: ${{ github.repository }}
        run: |
          (cd files && sha256sum -- *) > sums.txt
          gh release create "$GITHUB_REF_NAME" --verify-tag --title "$GITHUB_REF_NAME" --notes-file sums.txt files/*
```

Athanor waits for it, then writes your notes and your title on that release, and keeps its checksums when your notes have none.

- **Private repository**: its minutes are counted, those of Windows and macOS cost more. `ci.yml` then tests on Linux only, and every system is built on the tag.
- **Signing**: the key goes in the repository's secrets, added by the user (ask them, as `.athanor/guides/FOR_YOU.md` says), never in a file nor in a log. Without it, build unsigned and say in the notes how to open the program (Windows and macOS warn).

## Try here first, then GitHub

1. Run the same test, build and smoke commands here: they pass, and the built program really starts.
2. Another system you can reach here is tried too: Linux in a container or WSL. macOS, or a system you have not, is only seen on GitHub: note it in `.athanor/LOG.md`, never write that it was tried.
3. Check the workflows with `actionlint` (one portable program, in `$TOOLS`): no error.
4. Commit. Athanor pushes; GitHub's CI builds every system. Prepare the version (`.athanor/RELEASE.md`) once your own checks pass: Athanor publishes it only when that CI is green.

## When GitHub fails

`.athanor/CI_FAILED.md` or `.athanor/RELEASE_FAILED.md` gives the job, the step and the end of its log.

1. Find the cause in the log, and reproduce it here when this computer can. Correct the cause, in a new commit; look at the other systems for the same fault before you push.
2. Never make it green by hiding it: no test switched off, no `continue-on-error`, no system taken away without the user's word.
3. A fault of GitHub's (a machine lost, a download cut): nothing to correct. For the CI, an empty commit starts it again; for a version, write `.athanor/RELEASE.md` again.
4. The version goes out again under the same number when nothing was published, else under the next one.
