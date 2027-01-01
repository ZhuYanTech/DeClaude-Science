#!/usr/bin/env bash
# One supplemental build. Never replace an existing asset or publish to npm.
set -euo pipefail
test "$GITHUB_REF_NAME" = build-0.1.3-4
cd dist
tag=v0.1.3
base=DeClaude-Science-0.1.3
revision=$base-build.4-darwin-arm64
tgz=zhuyan-tech-declaude-science-0.1.3.tgz
url="https://github.com/$GH_REPO/releases/download/$tag"
gh release view "$tag" --json assets,body,isDraft,isPrerelease > before.json
jq -e '.isDraft == false and .isPrerelease == false' before.json >/dev/null

# The original tarball, not today's test build, must still match npm.
mkdir -p published
gh release download "$tag" -p "$tgz" -D published
curl -fsSL --retry 3 --max-time 90 "https://registry.npmjs.org/@zhuyan-tech/declaude-science/-/declaude-science-0.1.3.tgz" -o registry.tgz
cmp "published/$tgz" registry.tgz
for ext in dmg zip; do
  file="$revision.$ext"
  if ! jq -e --arg f "$file" 'any(.assets[]; .name == $f)' before.json >/dev/null; then
    mv "$base-darwin-arm64.$ext" "$file"
    gh release upload "$tag" "$file"
  fi
  gh release download "$tag" -p "$file" -D published
  if [[ -f "$file" ]]; then cmp "$file" "published/$file"; fi
done

gh release view "$tag" --json assets,body > after.json
jq -e --slurpfile old before.json '
  .body == $old[0].body and
  (([$old[0].assets[] | [.id,.name,.digest]] - [.assets[] | [.id,.name,.digest]]) == [])
' after.json >/dev/null
(cd published && sha256sum "$revision.dmg" "$revision.zip" "$tgz") > SHA256SUMS
while read -r hash file; do
  jq -e --arg f "$file" --arg digest "sha256:$hash" \
    'any(.assets[]; .name == $f and .digest == $digest)' after.json >/dev/null
done < SHA256SUMS

header="## v0.1.3 构建 4 · 中英文文案修正"
if ! jq -e --arg h "$header" '.body | startswith($h)' before.json >/dev/null; then
  {
    printf '%s\n\n[下载 DMG](%s.dmg) · [下载 ZIP](%s.zip) · [构建源码](https://github.com/%s/tree/%s)\n\n' \
      "$header" "$url/$revision" "$url/$revision" "$GH_REPO" "$GITHUB_REF_NAME"
    printf '已有 0.1.3 的用户请保存工作并退出，用文件名带 build.4 的安装包替换原应用。同版本不会触发自动更新。npm 0.1.3 和原标签仍对应构建 3。\n\n'
    sed "s|/blob/$tag/|/blob/$GITHUB_REF_NAME/|g" release-notes.md
    printf '\n## 构建 4 SHA-256\n\n```text\n'
    head -2 SHA256SUMS
    printf '```\n\n<details><summary>初版（构建 3）的说明与校验值</summary>\n\n'
    jq -r '.body' before.json
    printf '\n</details>\n'
  } > notes.md
  gh release edit "$tag" --notes-file notes.md
fi
gh release view "$tag" --json body --jq .body > public.md
grep -Fxq "$header" public.md
grep -Fq "$url/$revision.dmg" public.md
grep -Fq "$url/$revision.zip" public.md
while read -r line; do grep -Fq "$line" public.md; done < SHA256SUMS
{
  printf '%s\n\n已重新下载并核对 DMG、ZIP 和原始 npm 包。原始 tgz 与 npm 公网包逐字节一致。\n\n```text\n' "$header"
  cat SHA256SUMS
  printf '```\n'
} >> "$GITHUB_STEP_SUMMARY"
