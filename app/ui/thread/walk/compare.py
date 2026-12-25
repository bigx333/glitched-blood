#!/usr/bin/env python3
"""Compares two walks through the chat: which controls Tab reaches, and what the trees hold. cmp.py orig.txt ours.txt"""
import re,sys,difflib
R={"0":"group","1":"text","2":"button","3":"link","6":"switch","7":"slider","8":"field","9":"field","10":"image","11":"list","12":"scroll","16":"select","19":"splitter","27":"row","28":"menu"}
def read(p):
    out={};k=None
    for l in open(p):
        l=l.rstrip("\n")
        if l.startswith("== "): k=l[3:];out[k]=[];continue
        if k: out[k].append(l)
    return out
def item(l):
    """The role and the name in a line: `12 pop-up button "Region" = …`, or `12 28 "Region" …` in the original's."""
    m=re.match(r'^(?:\d+ (?=\d+ "|[a-z]))?([\w -]+?) "(.*?)"',l)
    return (R.get(m[1],m[1]),m[2]) if m else ("?",l)
a,b=read(sys.argv[1]),read(sys.argv[2])
for k in ["tab","shift+tab"]:
    x=[item(l)[1] for l in a.get(k,[])];y=[item(l)[1] for l in b.get(k,[])]
    print(f"== {k}: original {len(x)}, ours {len(y)}")
    for d in difflib.unified_diff(x,y,"original","ours",lineterm="",n=1): print(" ",d[:150])
for k in ["tree at the end"]:
    x=sorted({item(l) for l in a.get(k,[])});y=sorted({item(l) for l in b.get(k,[])})
    nx={i[1] for i in x};ny={i[1] for i in y}
    print(f"== {k}: only in the original");[print("  ",*i) for i in x if i[1] not in ny]
    print(f"== {k}: only in ours");[print("  ",*i) for i in y if i[1] not in nx]
