"""Publish the exact in-app policy wording in a readable Markdown document."""
import argparse
from pathlib import Path
import sys
sys.dont_write_bytecode=True
from play_bundle import policy

def render():
    assets=Path(__file__).resolve().parents[1]/'app/src/main/assets'
    sections=[]
    identities=set()
    for lang in ('en','ko'):
        data=(assets/f'privacy-{lang}.txt').read_bytes()
        identities.add(policy(data,lang))
        rows=[s.strip() for s in data.decode('utf-8').splitlines() if s.strip()]
        blocks=['# '+rows[0]]+rows[1:3]
        for s in rows[3:]:
            blocks.append(('## ' if len(s)<65 and '·' not in s else '')+s)
        sections.append('\n\n'.join(blocks))
    if len(identities)!=1:
        raise ValueError('Use identical developer and contact details in both languages.')
    return '\n\n---\n\n'.join(sections)+'\n'

if __name__=='__main__':
    parser=argparse.ArgumentParser()
    parser.add_argument('--check',action='store_true')
    args=parser.parse_args()
    dest=Path(__file__).resolve().parents[1]/'PRIVACY.md'
    data=render().encode('utf-8')
    if args.check:
        if dest.read_bytes()!=data:
            sys.exit('Refresh PRIVACY.md with python3 scripts/play-public-policy.py')
        print('Policy matches both in-app languages.')
    else:
        dest.write_bytes(data)
