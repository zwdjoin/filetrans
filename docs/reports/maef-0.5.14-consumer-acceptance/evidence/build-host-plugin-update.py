from __future__ import annotations
import hashlib
import json
import shutil
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parents[1]
assets = root / "maef-assets"
before = root / "evidence/managed-maef-plugin-before"
stage = Path("/workspace/maef-phase3-plugin-update-stage")
archive = root / "evidence/maef-plugin-update-0.5.14.zip"
if stage.exists():
    raise SystemExit(f"refusing to overwrite existing staging directory: {stage}")
stage.mkdir(parents=True)
canonical = assets / "maef"
current_manifest = json.loads((before / "plugin.json").read_text(encoding="utf-8"))
target_manifest = json.loads((canonical / "plugin.json").read_text(encoding="utf-8"))
old = dict(current_manifest); new = dict(target_manifest)
old_version = old.pop("version"); target_version = new.pop("version")
if old != new:
    raise SystemExit("root plugin metadata changed beyond version")
if current_manifest["extensions"]["com.openai"]["onboardingSkill"] != target_manifest["extensions"]["com.openai"]["onboardingSkill"]:
    raise SystemExit("Native onboarding entry changed")
(stage / "plugin.json").write_text((canonical / "plugin.json").read_text(encoding="utf-8"), encoding="utf-8")
compat = json.loads((before / ".codex-plugin/plugin.json").read_text(encoding="utf-8"))
if compat["name"] != target_manifest["name"] or compat["extensions"]["com.openai"]["onboardingSkill"] != target_manifest["extensions"]["com.openai"]["onboardingSkill"]:
    raise SystemExit("compatibility manifest identity/onboarding mismatch")
compat["version"] = target_version
compat_path = stage / ".codex-plugin/plugin.json"
compat_path.parent.mkdir(parents=True)
compat_path.write_text(json.dumps(compat, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
for skill in ("maef-native-development", "develop-cloud-environment"):
    src = canonical / "skills" / skill
    if not src.is_dir():
        raise SystemExit(f"missing canonical skill: {skill}")
    shutil.copytree(src, stage / "skills" / skill)
files = sorted(p for p in stage.rglob("*") if p.is_file())
if not (stage / "skills/maef-native-development/SKILL.md").is_file():
    raise SystemExit("Native skill entry missing")
if not (stage / "skills/develop-cloud-environment/SKILL.md").is_file():
    raise SystemExit("Cloud skill entry missing")
for skill in ("maef-native-development", "develop-cloud-environment"):
    p = stage / "skills" / skill / "SKILL.md"
    meta = p.read_text(encoding="utf-8").split("---", 2)
    if len(meta) < 3:
        raise SystemExit(f"invalid skill frontmatter: {skill}")
with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as z:
    for p in files:
        z.write(p, p.relative_to(stage).as_posix())
with zipfile.ZipFile(archive) as z:
    names = sorted(z.namelist())
    if names != sorted(p.relative_to(stage).as_posix() for p in files):
        raise SystemExit("archive member set mismatch")
    bad = z.testzip()
    if bad:
        raise SystemExit(f"corrupt archive member: {bad}")
    packaged_manifest = json.loads(z.read("plugin.json"))
    packaged_compat = json.loads(z.read(".codex-plugin/plugin.json"))
    if packaged_manifest["version"] != target_version or packaged_compat["version"] != target_version:
        raise SystemExit("version mismatch in update package")
    if packaged_manifest["extensions"]["com.openai"]["onboardingSkill"] != "./skills/maef-native-development/SKILL.md":
        raise SystemExit("Native onboarding path changed")
print(json.dumps({
    "old_plugin_version": old_version,
    "target_plugin_version": target_version,
    "native_onboarding": target_manifest["extensions"]["com.openai"]["onboardingSkill"],
    "native_skill_file_count": sum(p.is_file() for p in (stage / "skills/maef-native-development").rglob("*")),
    "cloud_skill_file_count": sum(p.is_file() for p in (stage / "skills/develop-cloud-environment").rglob("*")),
    "update_member_count": len(files),
    "archive": str(archive),
    "archive_sha256": hashlib.sha256(archive.read_bytes()).hexdigest(),
}, indent=2))
