import hashlib, json
from pathlib import Path
base=Path('/workspace/filetrans-maef-phase3/docs/reports/maef-0.5.14-consumer-acceptance')
old=base/'evidence/managed-maef-plugin-before'
source=base/'maef-assets/maef'
old_plugin=json.loads((old/'plugin.json').read_text())
new_plugin=json.loads((source/'plugin.json').read_text())
old_clone=dict(old_plugin); new_clone=dict(new_plugin)
old_ver=old_clone.pop('version',None); new_ver=new_clone.pop('version',None)
assert old_clone==new_clone, 'root plugin metadata changed beyond version'
assert old_plugin['extensions']['com.openai']['onboardingSkill']==new_plugin['extensions']['com.openai']['onboardingSkill']
old_skill=old/'skills/maef-native-development'
new_skill=source/'skills/maef-native-development'
def map_hash(folder):
 return {p.relative_to(folder).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in folder.rglob('*') if p.is_file()}
old_map=map_hash(old_skill); new_map=map_hash(new_skill)
print(json.dumps({'old_plugin_version':old_ver,'target_plugin_version':new_ver,'onboarding_preserved':True,'old_native_file_count':len(old_map),'target_native_file_count':len(new_map),'unchanged':[p for p,h in old_map.items() if new_map.get(p)==h],'changed':[p for p,h in old_map.items() if p in new_map and new_map[p]!=h],'removed':[p for p in old_map if p not in new_map],'added':[p for p in new_map if p not in old_map]},indent=2))
compat=json.loads((old/'.codex-plugin/plugin.json').read_text())
assert compat['extensions']['com.openai']['onboardingSkill']==new_plugin['extensions']['com.openai']['onboardingSkill']
assert compat['name']==new_plugin['name']
print('compat_onboarding_preserved=true')
