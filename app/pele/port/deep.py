# deep.py OUT: writes sources that nest as deep as fits in 50,000 characters, for every type, one to a line.
import json,sys
N=49900; out=[]
def add(name,src):
    if len(src.encode('utf-16-le'))//2>50000: raise SystemExit(f'{name} too long {len(src)}')
    out.append({'name':name,'src':src,'options':{}})
def fill(name,pre,op,mid,cl,post='',unclosed=True):
    """as many levels as fit; op and cl may take the level's number"""
    o=(lambda i:op) if isinstance(op,str) else op; c=(lambda i:cl) if isinstance(cl,str) else cl
    size=len(pre)+len(mid)+len(post); n=0
    while size+len(o(n))+len(c(n))<=N: size+=len(o(n))+len(c(n)); n+=1
    add(name,pre+''.join(o(i) for i in range(n))+mid+''.join(c(i) for i in reversed(range(n)))+post)
    if unclosed:
        size=len(pre)+len(mid); n=0
        while size+len(o(n))<=N: size+=len(o(n)); n+=1
        add(name+' unclosed',pre+''.join(o(i) for i in range(n))+mid)
heads={'flowchart':'flowchart TD\n A[x]-->B','sequence':'sequenceDiagram\n A->>B: x','class':'classDiagram\n class A','state':'stateDiagram-v2\n a --> b','er':'erDiagram\n A ||--o{ B : x','gantt':'gantt\n a: 2020-01-01, 3d','pie':'pie\n "a": 1','gitGraph':'gitGraph\n commit','mindmap':'mindmap\n a\n  b','journey':'journey\n a: 3: b','timeline':'timeline\n a: b','block':'block-beta\n a','c4':'C4Context\n Person(a,"b")','kanban':'kanban\n a\n  b','quadrant':'quadrantChart\n a: [0.2, 0.3]','xychart':'xychart-beta\n line [1,2]','requirement':'requirementDiagram\n element a {\n type: b\n }','packet':'packet\n 0-3: "a"','radar':'radar-beta\n axis a,b,c\n curve k{1,2,3}','sankey':'sankey-beta\na,b,1','treemap':'treemap\n"a": 1','treeView':'treeView-beta\n a','venn':'venn-beta\n set A','wardley':'wardley-beta\n component A [0.1,0.2]','architecture':'architecture-beta\n service a(cloud)[A]','cynefin':'cynefin-beta\n clear\n "a"','eventmodeling':'eventmodeling\ntf 01 ui A','railroad':'railroad-beta\na = terminal("x");','ishikawa':'ishikawa-beta\n a\n  b','swimlane':'swimlane-beta\n a-->b','agentflow':'agentflow-beta\n a-->b','usecase':'usecase-beta\nactor a','info':'info'}
# a directive and front matter for every type, since each reads its own part of them
for t,h in heads.items():
    tail='}%%\n'+h+'\n'
    fill(f'{t}: directive lists','%%{init: ','[','1',']',tail)
    fill(f'{t}: directive read by it','%%{init: {"'+t+'":{"padding":','[','7',']','}}'+tail,unclosed=False)
fl='flowchart TD\n A[x]-->B\n'
fill('directive objects','%%{init: ','{"flowchart":','{}','}','}%%\n'+fl)
fill('directive objects mixed','%%{init: {"flowchart":','[{"a":','null','}]','}}%%\n'+fl)
fill('directive lists of nulls','%%{init: {"flowchart":','[null,','"x"',']','}}%%\n'+fl)
fill('directive merged twice','%%{init: ','{"flowchart":','{}','}','}%%\n'+fl,unclosed=False)
fill('front matter flow lists','---\nconfig: ','[','1',']','\n---\n'+fl); fill('front matter flow objects','---\nconfig: ','{a: ','1','}','\n---\n'+fl)
fill('front matter brackets in quotes','---\ntitle: "','[','x',']','"\n---\n'+fl)
n=300; add('front matter indented','---\n'+''.join(' '*i+'a:\n' for i in range(n))+'---\n'+fl); add('front matter dashes','---\n'+'- '*20000+'a\n---\n'+fl)
add('many directives',('%%{init: {"flowchart":{"padding":1}}}%%\n'*1150)[:45000//40*40]+fl)
# label markup, in types with different label paths
labels={'b':('<b>','</b>'),'bi':('<b><i>','</i></b>'),'span':('<span style=x>','</span>'),'stars':('**','**'),'star':('*','*'),'star _':('*_','_*'),'star space':('* ',' *'),'under':('__','__'),'tick':('`','`'),'dollars':('$$','$$'),'braces':('$${','}$$'),'amp':('&amp;',''),'hash':('#35;',''),'nested amp':('&','amp;'),'lt':('<',''),'sub':('<sub>','</sub>'),'br':('<br>',''),'tex':('\\frac{','}'),'link':('[',']('),'code':('<code>','</code>')}
wraps={'flowchart':('flowchart TD\n A["','"]\n'),'flowchart md':('flowchart TD\n A["`','`"]\n'),'flowchart edge':('flowchart TD\n A-->|"','"|B\n'),'sequence':('sequenceDiagram\n A->>B: ','\n'),'class':('classDiagram\n class A["','"]\n'),'state':('stateDiagram-v2\n a : ','\n'),'mindmap':('mindmap\n a["`','`"]\n'),'pie title':('pie title ','\n "a": 1\n'),'er':('erDiagram\n A ||--o{ B : "','"\n'),'treemap':('treemap\n"','": 1\n'),'block':('block-beta\n a["','"]\n'),'c4':('C4Context\n Person(a,"','")\n'),'kanban':('kanban\n a[','\n]\n'),'timeline':('timeline\n a : ','\n'),'gantt':('gantt\n section ','\n a: 2020-01-01, 3d\n'),'requirement':('requirementDiagram\n requirement a {\n text: "','"\n }\n'),'usecase':('usecase-beta\nactor A("','")\n'),'agentflow':('agentflow-beta\n a["','"]\n')}
for w,(a,b) in wraps.items():
    for l,(o,c) in labels.items(): fill(f'{w} label {l}',a,o,'x',c,b,unclosed=w in('flowchart','flowchart md','sequence'))
# each type's own nesting
fill('flowchart subgraphs','flowchart TD\n',lambda i:f'subgraph s{i}\n','a-->b\n','end\n'); fill('flowchart subgraphs with edges','flowchart LR\n',lambda i:f'subgraph s{i}\nn{i}-->n{i+1}\n','a\n','end\n')
fill('flowchart subgraph directions','flowchart LR\n',lambda i:f'subgraph s{i}\ndirection {"TB" if i%2 else "LR"}\n','a-->b\n','end\n')
for k,(o,c) in {'(':'()','[':'[]','{':'{}','((':('((','))')}.items(): fill(f'flowchart shape {k}','flowchart TD\n A',o,'x',c,'\n')
add('flowchart chain','flowchart TD\n a'+'-->a'.join(str(i) for i in range(5900))+'\n'); add('flowchart ampersands','flowchart TD\n a'+' & a'.join(str(i) for i in range(5900))+'\n'); add('flowchart ampersands both','flowchart TD\n '+' & '.join(f'a{i}' for i in range(68))+' --> '+' & '.join(f'b{i}' for i in range(68))+'\n')
fill('swimlane subgraphs','swimlane-beta LR\n',lambda i:f'subgraph s{i}\n','a-->b\n','end\n'); fill('agentflow flows','agentflow-beta TB\n',lambda i:f'flow s{i}\n','a-->b\n','end\n'); fill('agentflow subgraphs','agentflow-beta TB\n',lambda i:f'subgraph s{i}\n','a-->b\n','end\n')
fill('agentflow metadata','agentflow-beta\n a@{ x: ','[','1',']',' }\n'); fill('flowchart metadata','flowchart TD\n a@{ label: ','[','1',']',' }\n'); fill('kanban metadata','kanban\n a\n  b@{ label: ','[','1',']',' }\n')
for k,op in {'loop':'loop x\n','alt':'alt x\n','par':'par x\n','rect':'rect red\n','critical':'critical x\n','opt':'opt x\n'}.items(): fill('sequence '+k,'sequenceDiagram\n',op,'A->>B: x\n','end\n')
add('sequence activations','sequenceDiagram\n'+'A->>+A: x\n'*2400+'A->>-A: x\n'*2400); fill('sequence links','sequenceDiagram\n participant A\n links A: ','[','1',']','\n'); fill('sequence properties','sequenceDiagram\n participant A\n properties A: {"class": ','[','1',']','}\n'); fill('sequence properties objects','sequenceDiagram\n participant A\n properties A: ','{"a":','1','}','\n')
fill('sequence config','sequenceDiagram\n participant A@{ "type": ','[','1',']',' }\n')
fill('class namespaces','classDiagram\n',lambda i:f'namespace n{i} {{\n','class A\n','}\n'); fill('class generics','classDiagram\n class A','~','T','~','\n'); fill('class generic lists','classDiagram\n class A {\n +','List~','T','~',' x\n}\n'); add('class inherits','classDiagram\n'+''.join(f'A{i}<|--A{i+1}\n' for i in range(3300))); add('class dotted namespace','classDiagram\nnamespace '+'.'.join('a'+str(i) for i in range(7000))+' {\nclass A\n}\n')
fill('state composites','stateDiagram-v2\n',lambda i:f'state s{i} {{\n','a --> b\n','}\n'); fill('state composites with edges','stateDiagram-v2\n',lambda i:f'state s{i} {{\n[*] --> t{i}\n','a\n','}\n'); fill('state old','stateDiagram\n',lambda i:f'state s{i} {{\n','a --> b\n','}\n'); add('state regions','stateDiagram-v2\nstate a {\n'+'x --> y\n--\n'*3700+'}\n')
fill('block nested','block-beta\n',lambda i:f'block:b{i}\n','a\n','end\n'); fill('block anonymous','block-beta\n','block\n','a\n','end\n'); fill('block columns','block-beta\n',lambda i:f'block:b{i}:2\ncolumns 2\n','a b\n','end\n')
fill('c4 boundaries','C4Context\n',lambda i:f'Boundary(b{i},"x"){{\n','Person(a,"b")\n','}\n'); fill('c4 deployment','C4Deployment\n',lambda i:f'Deployment_Node(b{i},"x"){{\n','Container(a,"b")\n','}\n')
add('architecture groups','architecture-beta\n group g0(cloud)[G]\n'+''.join(f' group g{i}[G] in g{i-1}\n' for i in range(1,1800))+' service a(cloud)[A] in g1799\n'); add('architecture chain','architecture-beta\n'+''.join(f' service s{i}[S]\n' for i in range(1100))+''.join(f' s{i}:R--L:s{i+1}\n' for i in range(1099)))
for t,h,f in (('mindmap','mindmap\n',lambda i:f'{" "*i}a\n'),('treemap','treemap\n',lambda i:f'{" "*i}"a"\n'),('treeView','treeView-beta\n',lambda i:f'{" "*i}a\n'),('ishikawa','ishikawa-beta\n',lambda i:f'{" "*i}a\n'),('kanban','kanban\n',lambda i:f'{" "*i}a\n'),('flat mindmap','mindmap\n a\n',lambda i:f'  b{i%10}\n')):
    s=h; i=0
    while len(s)+len(f(i))<N: s+=f(i); i+=1
    add(t+' levels',s)
add('mindmap wide tabs','mindmap\n'+''.join('\t'*i+'a\n' for i in range(300)))
s='treeView-beta\nroot/\n'; i=0
while len(s)+4*i+8<N: s+='│   '*i+'└── a\n'; i+=1
add('treeView boxes',s)
fill('usecase json lists','usecase-beta\njson J@{ "a": ','[','1',']',' }\n'); fill('usecase json objects','usecase-beta\njson J@','{"a":','1','}','\n'); fill('usecase json mixed','usecase-beta\njson J@{ "a": ','[{"b":','1','}]',' }\n'); fill('usecase json rows','usecase-beta\njson J@{ "a": ','[1,','1',',2]',' }\n'); fill('usecase boundaries','usecase-beta\n',lambda i:f'systemBoundary b{i}\n',' x[y]\n','end\n'); fill('usecase metadata','usecase-beta\nactor A("x")@{ type: ','[','1',']',' }\n')
fill('railroad optional','railroad-beta\na = ','optional(','terminal("x")',')',';\n'); fill('railroad choice','railroad-beta\na = ','choice(terminal("y"),','terminal("x")',')',';\n'); fill('railroad ebnf groups','railroad-ebnf-beta\na = ','(','"x"',')',';\n'); fill('railroad ebnf options','railroad-ebnf-beta\na = ','[','"x"',']',';\n'); fill('railroad ebnf repeats','railroad-ebnf-beta\na = ','{','"x"','}',';\n'); add('railroad ebnf postfix','railroad-ebnf-beta\na = b'+'*'*49000+';\n'); fill('railroad abnf','railroad-abnf-beta\na = ','[','"x"',']','\n;\n'); fill('railroad peg','railroad-peg-beta\na <- ','(','"x"',')',';\n'); fill('railroad ebnf sequence','railroad-ebnf-beta\na = ','("a" ','"x"',' "b")',';\n')
add('sankey chain','sankey-beta\n'+''.join(f'n{i},n{i+1},1\n' for i in range(3300))); add('gantt after chain','gantt\n dateFormat YYYY-MM-DD\n a0: a0, 2020-01-01, 1d\n'+''.join(f' t: a{i}, after a{i-1}, 1d\n' for i in range(1,1800))); add('gantt after backwards','gantt\n dateFormat YYYY-MM-DD\n'+''.join(f' t: a{i}, after a{i-1}, 1d\n' for i in range(1800,0,-1))+' a0: a0, 2020-01-01, 1d\n')
add('git branches','gitGraph\n'+''.join(f' branch b{i}\n commit\n' for i in range(2200))); add('git parallel','%%{init: {"gitGraph":{"parallelCommits":true}}}%%\ngitGraph\n'+''.join(f' branch b{i}\n commit\n' for i in range(2200)))
add('er chain','erDiagram\n'+''.join(f' A{i} ||--o{{ A{i+1} : x\n' for i in range(2000))); add('requirement chain','requirementDiagram\n'+''.join(f' element e{i} {{\n type: a\n }}\n' for i in range(800))+''.join(f' e{i} - copies -> e{i+1}\n' for i in range(799)))
add('venn sets','venn-beta\n'+''.join(f'set S{i}\n' for i in range(4000))); add('venn union','venn-beta\n'+''.join(f'set S{i}\n' for i in range(2000))+'union '+','.join(f'S{i}' for i in range(2000))+'\n'); add('timeline long','timeline\n'+' a : b : c\n'*4000); add('journey long','journey\n'+' a: 3: b, c\n'*3800); add('packet long','packet\n'+'+1: "a"\n'*6000); add('radar axes','radar-beta\n axis '+','.join(f'a{i}' for i in range(4000))+'\n curve k{'+','.join('1' for i in range(4000))+'}\n'); add('wardley chain','wardley-beta\n'+''.join(f'component c{i} [0.5, 0.5]\n' for i in range(1000))+''.join(f'c{i} -> c{i+1}\n' for i in range(999))); add('eventmodeling long','eventmodeling\n'+''.join(f'tf {i:03} cmd A{i}\n' for i in range(999))); add('xychart long','xychart-beta\n line ['+','.join('1' for i in range(24000))+']\n'); add('quadrant long','quadrantChart\n'+''.join(f' p{i}: [0.5, 0.5]\n' for i in range(2300))); add('pie long','pie\n'+''.join(f' "a{i}": 1\n' for i in range(3800))); add('cynefin long','cynefin-beta\n clear\n'+' "a"\n'*9000)
json_rows=[json.dumps(r) for r in out]
open(sys.argv[1],'w').write('\n'.join(json_rows)+'\n'); print(len(out))
