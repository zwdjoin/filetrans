import hashlib
import json
from pathlib import Path

root = Path(__file__).resolve().parents[1]
readback = json.loads((root / 'evidence/cloud-plugin-account-readback.json').read_text())
compat = json.loads((root / 'evidence/cloud-plugin-compat-readback.json').read_text())
source = root / 'maef-assets/maef'
expected = {
    'skills/develop-cloud-environment/MAEF_VERSION.json': 'skills/develop-cloud-environment/MAEF_VERSION.json',
    'skills/develop-cloud-environment/SKILL.md': 'skills/develop-cloud-environment/SKILL.md',
    'skills/develop-cloud-environment/agents/openai.yaml': 'skills/develop-cloud-environment/agents/openai.yaml',
    'skills/develop-cloud-environment/references/environment-architecture.md': 'skills/develop-cloud-environment/references/environment-architecture.md',
    'skills/develop-cloud-environment/references/setup-and-persistence.md': 'skills/develop-cloud-environment/references/setup-and-persistence.md',
    'skills/develop-cloud-environment/references/troubleshooting.md': 'skills/develop-cloud-environment/references/troubleshooting.md',
    'skills/develop-cloud-environment/sync.json': 'skills/develop-cloud-environment/sync.json',
}
contents = readback['contents']
checks = {}
for account_path, source_path in expected.items():
    account_bytes = contents[account_path].encode('utf-8')
    source_bytes = (source / source_path).read_bytes()
    checks[account_path] = {
        'bytes': len(account_bytes),
        'account_sha256': hashlib.sha256(account_bytes).hexdigest(),
        'source_sha256': hashlib.sha256(source_bytes).hexdigest(),
        'matches': account_bytes == source_bytes,
    }
plugin_manifest = json.loads(contents['plugin.json'])
plugin_manifest_matches = (plugin_manifest.get('name') == 'maef-cloud-environment' and
                           plugin_manifest.get('version') == readback['plugin']['version'] and
                           plugin_manifest.get('extensions', {}).get('com.openai', {}).get('onboardingSkill') ==
                           './skills/develop-cloud-environment/SKILL.md')
compat_content = compat['files']['.codex-plugin/plugin.json'].encode('utf-8')
checks['.codex-plugin/plugin.json'] = {
    'bytes': len(compat_content),
    'account_sha256': hashlib.sha256(compat_content).hexdigest(),
    'source_sha256': None,
    'matches': json.loads(compat_content)['extensions']['com.openai']['onboardingSkill'] == './skills/develop-cloud-environment/SKILL.md',
}
plugin = readback['plugin']
result = {
    'plugin_id': plugin['plugin_id'],
    'plugin_name': plugin['name'],
    'release_id': plugin['current_release_id'],
    'version': plugin['version'],
    'scope': plugin['scope'],
    'discoverability': plugin['discoverability'],
    'file_count': len(readback['files']),
    'missing_paths': readback.get('missing_paths', []),
    'checks': checks,
    'plugin_manifest_sha256': hashlib.sha256(contents['plugin.json'].encode('utf-8')).hexdigest(),
    'plugin_manifest_matches_name_version_and_cloud_onboarding': plugin_manifest_matches,
    'all_skill_payload_matches_source': all(v['matches'] for v in checks.values()),
    'compat_onboarding_points_to_cloud_skill': checks['.codex-plugin/plugin.json']['matches'],
}
(root / 'logs/phase3-cloud-plugin-readback-audit.json').write_text(json.dumps(result, indent=2, ensure_ascii=False) + '\n')
print(json.dumps(result, indent=2, ensure_ascii=False))
