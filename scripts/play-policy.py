"""Render the two in-app policy files into one static, offline, bilingual webpage."""
from html import escape
from pathlib import Path
import argparse
import sys
sys.dont_write_bytecode=True
from play_bundle import policy

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('output',type=Path)
    parser.add_argument('--draft',action='store_true',help='Mark drafts with a warning banner')
    args=parser.parse_args()
    base=Path(__file__).resolve().parent.parent/'app/src/main/assets'
    sections=[]
    contacts=[]
    for lang in ('en','ko'):
        rows=[s.strip() for s in (base/f'privacy-{lang}.txt').read_text(encoding='utf-8').splitlines() if s.strip()]
        try:
            contacts.append(policy(('\n'.join(rows)).encode('utf-8'),lang,'qa' if args.draft else 'release'))
        except ValueError as err:
            parser.error(str(err))
        sections.append(f'<article id="{lang}" lang="{lang}"><h1>{escape(rows[0])}</h1>')
        for i,s in enumerate(rows[1:],1):
            tag='h2' if i>2 and len(s)<65 and '·' not in s else 'p'
            sections.append(f'<{tag}>{escape(s)}</{tag}>')
        sections.append('</article>')
    if contacts[0]!=contacts[1]:parser.error('Privacy contacts do not match')
    note='<aside>Draft · 공개 전 개발자명과 개인정보 문의처를 확인하세요.</aside>' if args.draft else ''
    body='\n'.join(sections)
    html="""<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>zRelay Privacy Policy · 개인정보 처리방침</title>
<style>
*{box-sizing:border-box}body{margin:auto;padding:0 22px 80px;max-width:780px;background:white;color:#161616;font:17px/1.72 system-ui,sans-serif}
nav{display:flex;align-items:center;gap:20px;border-bottom:1px solid;padding:18px 0}b{margin-right:auto;font-size:25px;letter-spacing:-1px}
a{color:inherit;font-size:15px}h1,h2{line-height:1.24;letter-spacing:-.04em}h1{font-size:clamp(30px,6vw,48px);margin:48px 0 16px}
h2{font-size:25px;margin:40px 0 10px}p{overflow-wrap:anywhere;word-break:keep-all;margin:10px 0}aside{padding:12px 16px;background:#161616;color:white;margin-top:18px;font-size:14px}
article{padding:1px 0 48px;border-bottom:1px solid}article>p:nth-child(-n+3){color:#525252;font-size:15px;margin:0}
</style><nav><b>zRelay</b><a href="#en">English</a><a href="#ko" lang="ko">한국어</a></nav>"""+note+body+"</html>"
    if args.output.suffix.lower()!='.html':parser.error('Use an HTML output path')
    args.output.write_text(html,encoding='utf-8')
    print(f'Wrote {args.output} (no network access)')
if __name__=='__main__':main()
