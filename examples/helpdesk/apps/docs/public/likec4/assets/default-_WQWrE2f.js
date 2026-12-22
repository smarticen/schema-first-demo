var e=e=>{switch(e){case`generated_topology`:return`digraph {
    graph [TBbalance=min,
        bgcolor=transparent,
        compound=true,
        fontname=Arial,
        fontsize=20,
        labeljust=l,
        labelloc=t,
        layout=dot,
        likec4_viewId=generated_topology,
        nodesep=1.528,
        outputorder=nodesfirst,
        pad=0.209,
        rankdir=TB,
        ranksep=1.667,
        splines=spline
    ];
    node [color="#2563eb",
        fillcolor="#3b82f6",
        fontcolor="#eff6ff",
        fontname=Arial,
        label="\\N",
        penwidth=0,
        shape=rect,
        style=filled
    ];
    edge [arrowsize=0.75,
        color="#8D8D8D",
        fontcolor="#C9C9C9",
        fontname=Arial,
        fontsize=14,
        penwidth=2,
        style=""
    ];
    subgraph cluster_gateway {
        graph [color="#1e3524",
            fillcolor="#2c4e32",
            label=<<FONT POINT-SIZE="11" COLOR="#c2f0c2b3"><B>CONNECT + VANGUARD GATEWAY</B></FONT>>,
            likec4_depth=1,
            likec4_id=gateway,
            likec4_level=0,
            margin=32,
            style=filled
        ];
        ticket_v1_ticketservice [color="#2d5d39",
            fillcolor="#428a4f",
            fixedsize=true,
            fontcolor="#f8fafc",
            height=2.5,
            label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">TicketService</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c2f0c2">Go Usecase | domain: support | unit: monolith</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c2f0c2">客户工单生命周期与公开服务状态查询服务</FONT></TD></TR></TABLE>>,
            likec4_id="gateway.ticket_v1_ticketservice",
            likec4_level=1,
            margin="0.223,0.223",
            width=4.445];
    }
    web [color="#0369a1",
        fillcolor="#0284c7",
        fixedsize=true,
        fontcolor="#f0f9ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Helpdesk Board (React + Vite)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#B6ECF7">React 19, TypeScript, Connect-Query</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#B6ECF7">Type-safe ticket console built on<BR/>@sf/runtime and generated<BR/>@helpdesk/sdk</FONT></TD></TR></TABLE>>,
        likec4_id=web,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    web -> ticket_v1_ticketservice [arrowhead=normal,
        lhead=cluster_gateway,
        likec4_id=pgb536,
        minlen=1,
        style=dashed,
        xlabel=<<TABLE FIXEDSIZE="TRUE" WIDTH="136" HEIGHT="42" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">ConnectRPC / REST<BR/>+ Protovalidate</FONT></TD></TR></TABLE>>];
    bus [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.389,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Domain Event Bus</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#cbd5e1">runtime/go/events</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">In-process bus locally; swappable in<BR/>runtime/go/events</FONT></TD></TR></TABLE>>,
        likec4_id=bus,
        likec4_level=0,
        margin="0.278,0.223",
        width=4.445];
    ticket_v1_ticketservice -> bus [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="33" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">[...]</FONT></TD></TR></TABLE>>,
        likec4_id="75m65e",
        minlen=1,
        style=dashed];
    db_ticket_comments [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:ticket_comments</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table ticket_comments managed by Atlas<BR/>migrations and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_ticket_comments,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    ticket_v1_ticketservice -> db_ticket_comments [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id=gdkbok,
        minlen=1,
        style=dashed];
    db_tickets [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:tickets</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table tickets managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_tickets,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    ticket_v1_ticketservice -> db_tickets [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id=f7ukx4,
        minlen=1,
        style=dashed];
}
`;case`index`:return`digraph {
    graph [TBbalance=min,
        bgcolor=transparent,
        compound=true,
        fontname=Arial,
        fontsize=20,
        labeljust=l,
        labelloc=t,
        layout=dot,
        likec4_viewId=index,
        nodesep=1.528,
        outputorder=nodesfirst,
        pad=0.209,
        rankdir=TB,
        ranksep=1.667,
        splines=spline
    ];
    node [color="#2563eb",
        fillcolor="#3b82f6",
        fontcolor="#eff6ff",
        fontname=Arial,
        label="\\N",
        penwidth=0,
        shape=rect,
        style=filled
    ];
    edge [arrowsize=0.75,
        color="#8D8D8D",
        fontcolor="#C9C9C9",
        fontname=Arial,
        fontsize=14,
        penwidth=2,
        style=""
    ];
    agent [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Support Agent</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">Triages and resolves tickets via Helpdesk<BR/>console</FONT></TD></TR></TABLE>>,
        likec4_id=agent,
        likec4_level=0,
        margin="0.223,0.223",
        width=4.445];
    web [color="#0369a1",
        fillcolor="#0284c7",
        fixedsize=true,
        fontcolor="#f0f9ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Helpdesk Board (React + Vite)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#B6ECF7">React 19, TypeScript, Connect-Query</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#B6ECF7">Type-safe ticket console built on<BR/>@sf/runtime and generated<BR/>@helpdesk/sdk</FONT></TD></TR></TABLE>>,
        likec4_id=web,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    agent -> web [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="162" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">Triages tickets &amp; replies</FONT></TD></TR></TABLE>>,
        likec4_id="16yafer",
        style=dashed];
    docs [color="#4f46e5",
        fillcolor="#6366f1",
        fixedsize=true,
        fontcolor="#eef2ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Helpdesk Docs (Astro Starlight)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c7d2fe">Astro Starlight, Scalar, LikeC4</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c7d2fe">Scalar OpenAPI 3.1, LikeC4 views, tbls<BR/>ERD, specs, and AI Context</FONT></TD></TR></TABLE>>,
        likec4_id=docs,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    agent -> docs [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="183" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">Reads API &amp; schema specs</FONT></TD></TR></TABLE>>,
        likec4_id="1vuvax4",
        style=dashed];
    gateway [color="#2d5d39",
        fillcolor="#428a4f",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Connect + Vanguard Gateway</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c2f0c2">Go, connect-go v2, vanguard</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c2f0c2">Exposes ConnectRPC v2, gRPC, gRPC-<BR/>Web, and REST/JSON on :8081</FONT></TD></TR></TABLE>>,
        likec4_id=gateway,
        likec4_level=0,
        margin="0.223,0.223",
        width=4.445];
    web -> gateway [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="136" HEIGHT="42" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">ConnectRPC / REST<BR/>+ Protovalidate</FONT></TD></TR></TABLE>>,
        likec4_id=pgb536,
        style=dashed];
    docs -> gateway [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="187" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">Scalar Try-It-Out REST calls</FONT></TD></TR></TABLE>>,
        likec4_id="11ly3mx",
        style=dashed];
    db_ticket_comments [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:ticket_comments</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table ticket_comments managed by Atlas<BR/>migrations and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_ticket_comments,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    gateway -> db_ticket_comments [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id=zcg0g,
        minlen=1,
        style=dashed];
    db_tickets [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:tickets</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table tickets managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_tickets,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    gateway -> db_tickets [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="1ws4mqk",
        minlen=1,
        style=dashed];
    bus [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.389,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Domain Event Bus</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#cbd5e1">runtime/go/events</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">In-process bus locally; swappable in<BR/>runtime/go/events</FONT></TD></TR></TABLE>>,
        likec4_id=bus,
        likec4_level=0,
        margin="0.278,0.223",
        width=4.445];
    gateway -> bus [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="33" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">[...]</FONT></TD></TR></TABLE>>,
        likec4_id="1qyzvfa",
        minlen=1,
        style=dashed];
}
`;default:throw Error(`Unknown viewId: `+e)}},t=e=>{switch(e){case`generated_topology`:return`<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN"
 "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<!-- Generated by graphviz version 16.1.0 (0)
 -->
<!-- Pages: 1 -->
<svg width="1210pt" height="837pt"
 viewBox="0.00 0.00 1210.00 837.00" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
<g id="graph0" class="graph" transform="scale(1 1) rotate(0) translate(15.05 822.25)">
<g id="clust1" class="cluster">
<title>cluster_gateway</title>
<polygon fill="#2c4e32" stroke="#1e3524" points="398.02,-293 398.02,-558.2 782.02,-558.2 782.02,-293 398.02,-293"/>
<text xml:space="preserve" text-anchor="start" x="406.02" y="-545.3" font-family="Arial" font-weight="bold" font-size="11.00" fill="#c2f0c2" fill-opacity="0.701961">CONNECT + VANGUARD GATEWAY</text>
</g>
<!-- ticket_v1_ticketservice -->
<g id="node1" class="node">
<title>ticket_v1_ticketservice</title>
<polygon fill="#428a4f" stroke="#2d5d39" stroke-width="0" points="750.04,-505 430,-505 430,-325 750.04,-325 750.04,-505"/>
<text xml:space="preserve" text-anchor="start" x="530.01" y="-427.8" font-family="Arial" font-size="20.00" fill="#f8fafc">TicketService</text>
<text xml:space="preserve" text-anchor="start" x="458.38" y="-406.8" font-family="Arial" font-size="13.00" fill="#c2f0c2">Go Usecase | domain: support | unit: monolith</text>
<text xml:space="preserve" text-anchor="start" x="471.25" y="-385.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">客户工单生命周期与公开服务状态查询服务</text>
</g>
<!-- bus -->
<g id="node2" class="node">
<title>bus</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="320.04,-176 0,-176 0,-4 320.04,-4 320.04,-176"/>
<text xml:space="preserve" text-anchor="start" x="77.2" y="-111.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Domain Event Bus</text>
<text xml:space="preserve" text-anchor="start" x="108.35" y="-90.8" font-family="Arial" font-size="13.00" fill="#cbd5e1">runtime/go/events</text>
<text xml:space="preserve" text-anchor="start" x="39.96" y="-69.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">In&#45;process bus locally; swappable in</text>
<text xml:space="preserve" text-anchor="start" x="100.4" y="-51.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">runtime/go/events</text>
</g>
<!-- db_ticket_comments -->
<g id="node3" class="node">
<title>db_ticket_comments</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-172.67 678.32,-180 590.02,-180 501.72,-180 430,-172.67 430,-163.64 430,-163.64 430,-16.36 430,-16.36 430,-7.33 501.72,0 590.02,0 678.32,0 750.04,-7.33 750.04,-16.36 750.04,-16.36 750.04,-163.64 750.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-154.61 678.32,-147.27 590.02,-147.27 501.72,-147.27 430,-154.61 430,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="501.09" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:ticket_comments</text>
<text xml:space="preserve" text-anchor="start" x="490.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="450.79" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table ticket_comments managed by Atlas</text>
<text xml:space="preserve" text-anchor="start" x="525.41" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">migrations and sqlc</text>
</g>
<!-- db_tickets -->
<g id="node4" class="node">
<title>db_tickets</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M1180.02,-163.64C1180.02,-172.67 1108.3,-180 1020,-180 931.7,-180 859.98,-172.67 859.98,-163.64 859.98,-163.64 859.98,-16.36 859.98,-16.36 859.98,-7.33 931.7,0 1020,0 1108.3,0 1180.02,-7.33 1180.02,-16.36 1180.02,-16.36 1180.02,-163.64 1180.02,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M1180.02,-163.64C1180.02,-154.61 1108.3,-147.27 1020,-147.27 931.7,-147.27 859.98,-154.61 859.98,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="977.76" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:tickets</text>
<text xml:space="preserve" text-anchor="start" x="920.66" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="879.1" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table tickets managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="992.07" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- web -->
<g id="node5" class="node">
<title>web</title>
<polygon fill="#0284c7" stroke="#0369a1" stroke-width="0" points="750.04,-807.2 430,-807.2 430,-627.2 750.04,-627.2 750.04,-807.2"/>
<text xml:space="preserve" text-anchor="start" x="454.68" y="-748" font-family="Arial" font-size="20.00" fill="#f0f9ff">Helpdesk Board (React + Vite)</text>
<text xml:space="preserve" text-anchor="start" x="481.64" y="-727" font-family="Arial" font-size="13.00" fill="#b6ecf7">React 19, TypeScript, Connect&#45;Query</text>
<text xml:space="preserve" text-anchor="start" x="482.88" y="-705.4" font-family="Arial" font-size="15.00" fill="#b6ecf7">Type&#45;safe ticket console built on</text>
<text xml:space="preserve" text-anchor="start" x="499.02" y="-687.4" font-family="Arial" font-size="15.00" fill="#b6ecf7">@sf/runtime and generated</text>
<text xml:space="preserve" text-anchor="start" x="538.63" y="-669.4" font-family="Arial" font-size="15.00" fill="#b6ecf7">@helpdesk/sdk</text>
</g>
<!-- ticket_v1_ticketservice&#45;&gt;bus -->
<g id="edge1" class="edge">
<title>ticket_v1_ticketservice&#45;&gt;bus</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M471.67,-325.1C412.43,-280.6 340.82,-226.81 281.2,-182.02"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="282.86,-179.98 275.28,-177.58 279.7,-184.18 282.86,-179.98"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="387.91,-240 387.91,-265 420.91,-265 420.91,-240 387.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="387.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">[...]</text>
</g>
<!-- ticket_v1_ticketservice&#45;&gt;db_ticket_comments -->
<g id="edge2" class="edge">
<title>ticket_v1_ticketservice&#45;&gt;db_ticket_comments</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M590.02,-325.31C590.02,-283.82 590.02,-234.21 590.02,-191.35"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="592.65,-191.42 590.02,-183.92 587.4,-191.42 592.65,-191.42"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="590.02,-240 590.02,-265 740.02,-265 740.02,-240 590.02,-240"/>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- ticket_v1_ticketservice&#45;&gt;db_tickets -->
<g id="edge3" class="edge">
<title>ticket_v1_ticketservice&#45;&gt;db_tickets</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M708.37,-325.1C766.66,-281.31 836.93,-228.53 895.97,-184.18"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="897.38,-186.4 901.8,-179.8 894.23,-182.21 897.38,-186.4"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="817.91,-240 817.91,-265 967.91,-265 967.91,-240 817.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="817.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- web&#45;&gt;ticket_v1_ticketservice -->
<g id="edge4" class="edge">
<title>web&#45;&gt;ticket_v1_ticketservice</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M590.02,-627.35C590.02,-608.82 590.02,-588.79 590.02,-568.7"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="592.65,-568.73 590.02,-561.23 587.4,-568.73 592.65,-568.73"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="590.02,-550.6 590.02,-592.6 726.02,-592.6 726.02,-550.6 590.02,-550.6"/>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-578.6" font-family="Arial" font-size="14.00" fill="#c9c9c9">ConnectRPC / REST</text>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-561.8" font-family="Arial" font-size="14.00" fill="#c9c9c9">+ Protovalidate</text>
</g>
</g>
</svg>
`;case`index`:return`<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN"
 "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<!-- Generated by graphviz version 16.1.0 (0)
 -->
<!-- Pages: 1 -->
<svg width="1210pt" height="1202pt"
 viewBox="0.00 0.00 1210.00 1202.00" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
<g id="graph0" class="graph" transform="scale(1 1) rotate(0) translate(15.05 1187.05)">
<!-- agent -->
<g id="node1" class="node">
<title>agent</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="750.04,-1172 430,-1172 430,-992 750.04,-992 750.04,-1172"/>
<text xml:space="preserve" text-anchor="start" x="526.08" y="-1094" font-family="Arial" font-size="20.00" fill="#f8fafc">Support Agent</text>
<text xml:space="preserve" text-anchor="start" x="452.04" y="-1071" font-family="Arial" font-size="15.00" fill="#cbd5e1">Triages and resolves tickets via Helpdesk</text>
<text xml:space="preserve" text-anchor="start" x="564.17" y="-1053" font-family="Arial" font-size="15.00" fill="#cbd5e1">console</text>
</g>
<!-- web -->
<g id="node2" class="node">
<title>web</title>
<polygon fill="#0284c7" stroke="#0369a1" stroke-width="0" points="536.04,-847 216,-847 216,-667 536.04,-667 536.04,-847"/>
<text xml:space="preserve" text-anchor="start" x="240.68" y="-787.8" font-family="Arial" font-size="20.00" fill="#f0f9ff">Helpdesk Board (React + Vite)</text>
<text xml:space="preserve" text-anchor="start" x="267.64" y="-766.8" font-family="Arial" font-size="13.00" fill="#b6ecf7">React 19, TypeScript, Connect&#45;Query</text>
<text xml:space="preserve" text-anchor="start" x="268.88" y="-745.2" font-family="Arial" font-size="15.00" fill="#b6ecf7">Type&#45;safe ticket console built on</text>
<text xml:space="preserve" text-anchor="start" x="285.02" y="-727.2" font-family="Arial" font-size="15.00" fill="#b6ecf7">@sf/runtime and generated</text>
<text xml:space="preserve" text-anchor="start" x="324.63" y="-709.2" font-family="Arial" font-size="15.00" fill="#b6ecf7">@helpdesk/sdk</text>
</g>
<!-- docs -->
<g id="node3" class="node">
<title>docs</title>
<polygon fill="#6366f1" stroke="#4f46e5" stroke-width="0" points="966.04,-847 646,-847 646,-667 966.04,-667 966.04,-847"/>
<text xml:space="preserve" text-anchor="start" x="666.53" y="-778.8" font-family="Arial" font-size="20.00" fill="#eef2ff">Helpdesk Docs (Astro Starlight)</text>
<text xml:space="preserve" text-anchor="start" x="719.32" y="-757.8" font-family="Arial" font-size="13.00" fill="#c7d2fe">Astro Starlight, Scalar, LikeC4</text>
<text xml:space="preserve" text-anchor="start" x="675.54" y="-736.2" font-family="Arial" font-size="15.00" fill="#c7d2fe">Scalar OpenAPI 3.1, LikeC4 views, tbls</text>
<text xml:space="preserve" text-anchor="start" x="712.64" y="-718.2" font-family="Arial" font-size="15.00" fill="#c7d2fe">ERD, specs, and AI Context</text>
</g>
<!-- gateway -->
<g id="node4" class="node">
<title>gateway</title>
<polygon fill="#428a4f" stroke="#2d5d39" stroke-width="0" points="750.04,-505 430,-505 430,-325 750.04,-325 750.04,-505"/>
<text xml:space="preserve" text-anchor="start" x="455.77" y="-436.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Connect + Vanguard Gateway</text>
<text xml:space="preserve" text-anchor="start" x="506.19" y="-415.8" font-family="Arial" font-size="13.00" fill="#c2f0c2">Go, connect&#45;go v2, vanguard</text>
<text xml:space="preserve" text-anchor="start" x="454.55" y="-394.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">Exposes ConnectRPC v2, gRPC, gRPC&#45;</text>
<text xml:space="preserve" text-anchor="start" x="482.47" y="-376.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">Web, and REST/JSON on :8081</text>
</g>
<!-- db_ticket_comments -->
<g id="node5" class="node">
<title>db_ticket_comments</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-172.67 248.32,-180 160.02,-180 71.72,-180 0,-172.67 0,-163.64 0,-163.64 0,-16.36 0,-16.36 0,-7.33 71.72,0 160.02,0 248.32,0 320.04,-7.33 320.04,-16.36 320.04,-16.36 320.04,-163.64 320.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-154.61 248.32,-147.27 160.02,-147.27 71.72,-147.27 0,-154.61 0,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="71.09" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:ticket_comments</text>
<text xml:space="preserve" text-anchor="start" x="60.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="20.79" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table ticket_comments managed by Atlas</text>
<text xml:space="preserve" text-anchor="start" x="95.41" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">migrations and sqlc</text>
</g>
<!-- db_tickets -->
<g id="node6" class="node">
<title>db_tickets</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-172.67 678.32,-180 590.02,-180 501.72,-180 430,-172.67 430,-163.64 430,-163.64 430,-16.36 430,-16.36 430,-7.33 501.72,0 590.02,0 678.32,0 750.04,-7.33 750.04,-16.36 750.04,-16.36 750.04,-163.64 750.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-154.61 678.32,-147.27 590.02,-147.27 501.72,-147.27 430,-154.61 430,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="547.78" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:tickets</text>
<text xml:space="preserve" text-anchor="start" x="490.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="449.12" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table tickets managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="562.09" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- bus -->
<g id="node7" class="node">
<title>bus</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="1180.02,-176 859.98,-176 859.98,-4 1180.02,-4 1180.02,-176"/>
<text xml:space="preserve" text-anchor="start" x="937.18" y="-111.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Domain Event Bus</text>
<text xml:space="preserve" text-anchor="start" x="968.33" y="-90.8" font-family="Arial" font-size="13.00" fill="#cbd5e1">runtime/go/events</text>
<text xml:space="preserve" text-anchor="start" x="899.94" y="-69.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">In&#45;process bus locally; swappable in</text>
<text xml:space="preserve" text-anchor="start" x="960.38" y="-51.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">runtime/go/events</text>
</g>
<!-- agent&#45;&gt;web -->
<g id="edge1" class="edge">
<title>agent&#45;&gt;web</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M512.5,-992.21C497.03,-972.9 481.43,-952.19 468.02,-932 452.19,-908.17 436.88,-881.32 423.44,-855.97"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="425.79,-854.8 419.98,-849.38 421.14,-857.24 425.79,-854.8"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="468.02,-907 468.02,-932 630.02,-932 630.02,-907 468.02,-907"/>
<text xml:space="preserve" text-anchor="start" x="468.02" y="-918" font-family="Arial" font-size="14.00" fill="#c9c9c9">Triages tickets &amp; replies</text>
</g>
<!-- agent&#45;&gt;docs -->
<g id="edge2" class="edge">
<title>agent&#45;&gt;docs</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M649.33,-992.31C677.72,-949.85 711.79,-898.9 740.9,-855.37"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="742.98,-856.98 744.98,-849.29 738.62,-854.06 742.98,-856.98"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="704.5,-907 704.5,-932 887.5,-932 887.5,-907 704.5,-907"/>
<text xml:space="preserve" text-anchor="start" x="704.5" y="-918" font-family="Arial" font-size="14.00" fill="#c9c9c9">Reads API &amp; schema specs</text>
</g>
<!-- web&#45;&gt;gateway -->
<g id="edge3" class="edge">
<title>web&#45;&gt;gateway</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M426.32,-667.27C445.19,-634.79 467.12,-597.95 488.02,-565 498.77,-548.05 510.52,-530.26 522.11,-513.11"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="524.04,-514.94 526.07,-507.26 519.69,-512 524.04,-514.94"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="488.02,-565 488.02,-607 624.02,-607 624.02,-565 488.02,-565"/>
<text xml:space="preserve" text-anchor="start" x="488.02" y="-593" font-family="Arial" font-size="14.00" fill="#c9c9c9">ConnectRPC / REST</text>
<text xml:space="preserve" text-anchor="start" x="488.02" y="-576.2" font-family="Arial" font-size="14.00" fill="#c9c9c9">+ Protovalidate</text>
</g>
<!-- docs&#45;&gt;gateway -->
<g id="edge4" class="edge">
<title>docs&#45;&gt;gateway</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M749.55,-667.11C719.6,-619.97 682.74,-561.95 652,-513.56"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="654.39,-512.43 648.15,-507.51 649.96,-515.25 654.39,-512.43"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="710.95,-573.5 710.95,-598.5 897.95,-598.5 897.95,-573.5 710.95,-573.5"/>
<text xml:space="preserve" text-anchor="start" x="710.95" y="-584.5" font-family="Arial" font-size="14.00" fill="#c9c9c9">Scalar Try&#45;It&#45;Out REST calls</text>
</g>
<!-- gateway&#45;&gt;db_ticket_comments -->
<g id="edge5" class="edge">
<title>gateway&#45;&gt;db_ticket_comments</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M471.67,-325.1C413.38,-281.31 343.11,-228.53 284.07,-184.18"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="285.81,-182.21 278.24,-179.8 282.66,-186.4 285.81,-182.21"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="387.91,-240 387.91,-265 537.91,-265 537.91,-240 387.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="387.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- gateway&#45;&gt;db_tickets -->
<g id="edge6" class="edge">
<title>gateway&#45;&gt;db_tickets</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M590.02,-325.31C590.02,-283.82 590.02,-234.21 590.02,-191.35"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="592.65,-191.42 590.02,-183.92 587.4,-191.42 592.65,-191.42"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="590.02,-240 590.02,-265 740.02,-265 740.02,-240 590.02,-240"/>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- gateway&#45;&gt;bus -->
<g id="edge7" class="edge">
<title>gateway&#45;&gt;bus</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M708.37,-325.1C767.61,-280.6 839.22,-226.81 898.84,-182.02"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="900.34,-184.18 904.76,-177.58 897.18,-179.98 900.34,-184.18"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="817.91,-240 817.91,-265 850.91,-265 850.91,-240 817.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="817.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">[...]</text>
</g>
</g>
</svg>
`;default:throw Error(`Unknown viewId: `+e)}};export{e as dotSource,t as svgSource};