import json,sys
d=json.load(open(f'e2e/{sys.argv[1]}/results/{sys.argv[2]}.json',encoding='utf-8'))
print(d['seconds'],d.get('suffix'))
for r in d['results']: print(r['result'],r['sc'],r['step'],'::',r['note'][:300] if r['result']!='PASS' else '')
