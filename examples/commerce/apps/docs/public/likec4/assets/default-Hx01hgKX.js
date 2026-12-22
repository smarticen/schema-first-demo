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
            margin=40,
            style=filled
        ];
        order_v1_orderservice [color="#2d5d39",
            fillcolor="#428a4f",
            fixedsize=true,
            fontcolor="#f8fafc",
            height=2.5,
            label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">OrderService</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c2f0c2">Go Usecase | domain: commerce | unit: monolith</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c2f0c2">核心订单创建、查询与取消生命周期服务</FONT></TD></TR></TABLE>>,
            likec4_id="gateway.order_v1_orderservice",
            likec4_level=1,
            margin="0.223,0.223",
            width=4.445];
        user_v1_userservice [color="#2d5d39",
            fillcolor="#428a4f",
            fixedsize=true,
            fontcolor="#f8fafc",
            height=2.5,
            label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">UserService</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c2f0c2">Go Usecase | domain: identity | unit: monolith</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c2f0c2">核心用户档案与身份查询服务</FONT></TD></TR></TABLE>>,
            likec4_id="gateway.user_v1_userservice",
            likec4_level=1,
            margin="0.223,0.223",
            width=4.445];
    }
    web [color="#0369a1",
        fillcolor="#0284c7",
        fixedsize=true,
        fontcolor="#f0f9ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Commerce Console<BR/>(React + Vite)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#B6ECF7">React 19, TypeScript, Connect-Query</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#B6ECF7">Type-safe frontend built on @sf/runtime<BR/>and generated @commerce/sdk</FONT></TD></TR></TABLE>>,
        likec4_id=web,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    web -> order_v1_orderservice [arrowhead=normal,
        lhead=cluster_gateway,
        likec4_id=pgb536,
        minlen=1,
        style=dashed,
        xlabel=<<TABLE FIXEDSIZE="TRUE" WIDTH="136" HEIGHT="42" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">ConnectRPC / REST<BR/>+ Protovalidate</FONT></TD></TR></TABLE>>];
    order_v1_orderservice -> user_v1_userservice [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="195" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">InternalClient (in-proc / RPC)</FONT></TD></TR></TABLE>>,
        likec4_id="1l96nxm",
        minlen=0,
        style=dashed,
        weight=2];
    db_order_items [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:order_items</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table order_items managed by Atlas<BR/>migrations and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_order_items,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    order_v1_orderservice -> db_order_items [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="22nxe0",
        minlen=1,
        style=dashed];
    db_orders [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:orders</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table orders managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_orders,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    order_v1_orderservice -> db_orders [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="1we73du",
        minlen=1,
        style=dashed];
    bus [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.389,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Domain Event Bus</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#cbd5e1">runtime/go/events</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">In-process bus locally; swappable to<BR/>NATS/Kafka in runtime/go/events</FONT></TD></TR></TABLE>>,
        likec4_id=bus,
        likec4_level=0,
        margin="0.278,0.223",
        width=4.445];
    order_v1_orderservice -> bus [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="33" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">[...]</FONT></TD></TR></TABLE>>,
        likec4_id=t2nz42,
        style=dashed];
    user_v1_userservice -> bus [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="165" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">emits UserCreatedEvent</FONT></TD></TR></TABLE>>,
        likec4_id="1ppk8ki",
        style=dashed];
    db_users [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:users</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table users managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_users,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    user_v1_userservice -> db_users [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="1svz865",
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
    user [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Operator</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">Manages users and orders via the<BR/>Commerce web console</FONT></TD></TR></TABLE>>,
        likec4_id=user,
        likec4_level=0,
        margin="0.223,0.223",
        width=4.445];
    web [color="#0369a1",
        fillcolor="#0284c7",
        fixedsize=true,
        fontcolor="#f0f9ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Commerce Console<BR/>(React + Vite)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#B6ECF7">React 19, TypeScript, Connect-Query</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#B6ECF7">Type-safe frontend built on @sf/runtime<BR/>and generated @commerce/sdk</FONT></TD></TR></TABLE>>,
        likec4_id=web,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    user -> web [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="163" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">Manages users &amp; orders</FONT></TD></TR></TABLE>>,
        likec4_id="4agz2j",
        style=dashed];
    docs [color="#4f46e5",
        fillcolor="#6366f1",
        fixedsize=true,
        fontcolor="#eef2ff",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Commerce Docs<BR/>(Astro Starlight)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c7d2fe">Astro Starlight, Scalar, LikeC4</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c7d2fe">Scalar OpenAPI 3.1, LikeC4 views, tbls<BR/>ERD, specs, and AI Context</FONT></TD></TR></TABLE>>,
        likec4_id=docs,
        likec4_level=0,
        margin="0.278,0.306",
        width=4.445];
    user -> docs [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="219" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">Explores API &amp; architecture docs</FONT></TD></TR></TABLE>>,
        likec4_id="1ykvxts",
        style=dashed];
    gateway [color="#2d5d39",
        fillcolor="#428a4f",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Connect + Vanguard Gateway</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#c2f0c2">Go, connect-go v2, vanguard</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#c2f0c2">Exposes ConnectRPC v2, gRPC, gRPC-<BR/>Web, and REST/JSON on :8080</FONT></TD></TR></TABLE>>,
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
    db_order_items [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:order_items</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table order_items managed by Atlas<BR/>migrations and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_order_items,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    gateway -> db_order_items [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="1dxlyxo",
        minlen=1,
        style=dashed];
    db_orders [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:orders</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table orders managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_orders,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    gateway -> db_orders [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="12g69fa",
        minlen=1,
        style=dashed];
    db_users [color="#7E451D",
        fillcolor="#A35829",
        fixedsize=true,
        fontcolor="#FFE0C2",
        height=2.5,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">db:users</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#f9b27c">SQLite (local) / PostgreSQL (prod)</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#f9b27c">Table users managed by Atlas migrations<BR/>and sqlc</FONT></TD></TR></TABLE>>,
        likec4_id=db_users,
        likec4_level=0,
        margin="0.223,0",
        penwidth=2,
        shape=cylinder,
        width=4.445];
    gateway -> db_users [arrowhead=normal,
        label=<<TABLE FIXEDSIZE="TRUE" WIDTH="150" HEIGHT="25" BORDER="0" CELLPADDING="0" CELLSPACING="0" BGCOLOR="#18191BA0"><TR><TD ALIGN="TEXT" BALIGN="LEFT"><FONT POINT-SIZE="14">sqlc compiled queries</FONT></TD></TR></TABLE>>,
        likec4_id="18mjbzd",
        minlen=1,
        style=dashed];
    bus [color="#475569",
        fillcolor="#64748b",
        fixedsize=true,
        fontcolor="#f8fafc",
        height=2.389,
        label=<<TABLE BORDER="0" CELLPADDING="0" CELLSPACING="4"><TR><TD><FONT POINT-SIZE="20">Domain Event Bus</FONT></TD></TR><TR><TD><FONT POINT-SIZE="13" COLOR="#cbd5e1">runtime/go/events</FONT></TD></TR><TR><TD><FONT POINT-SIZE="15" COLOR="#cbd5e1">In-process bus locally; swappable to<BR/>NATS/Kafka in runtime/go/events</FONT></TD></TR></TABLE>>,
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
<svg width="1640pt" height="845pt"
 viewBox="0.00 0.00 1640.00 845.00" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
<g id="graph0" class="graph" transform="scale(1 1) rotate(0) translate(15.05 830.25)">
<g id="clust1" class="cluster">
<title>cluster_gateway</title>
<polygon fill="#2c4e32" stroke="#1e3524" points="390.02,-285 390.02,-566.2 1415,-566.2 1415,-285 390.02,-285"/>
<text xml:space="preserve" text-anchor="start" x="398.02" y="-553.3" font-family="Arial" font-weight="bold" font-size="11.00" fill="#c2f0c2" fill-opacity="0.701961">CONNECT + VANGUARD GATEWAY</text>
</g>
<!-- order_v1_orderservice -->
<g id="node1" class="node">
<title>order_v1_orderservice</title>
<polygon fill="#428a4f" stroke="#2d5d39" stroke-width="0" points="750.04,-505 430,-505 430,-325 750.04,-325 750.04,-505"/>
<text xml:space="preserve" text-anchor="start" x="531.11" y="-427.8" font-family="Arial" font-size="20.00" fill="#f8fafc">OrderService</text>
<text xml:space="preserve" text-anchor="start" x="449.72" y="-406.8" font-family="Arial" font-size="13.00" fill="#c2f0c2">Go Usecase | domain: commerce | unit: monolith</text>
<text xml:space="preserve" text-anchor="start" x="477.5" y="-385.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">核心订单创建、查询与取消生命周期服务</text>
</g>
<!-- user_v1_userservice -->
<g id="node2" class="node">
<title>user_v1_userservice</title>
<polygon fill="#428a4f" stroke="#2d5d39" stroke-width="0" points="1375.02,-505 1054.98,-505 1054.98,-325 1375.02,-325 1375.02,-505"/>
<text xml:space="preserve" text-anchor="start" x="1160.54" y="-427.8" font-family="Arial" font-size="20.00" fill="#f8fafc">UserService</text>
<text xml:space="preserve" text-anchor="start" x="1084.45" y="-406.8" font-family="Arial" font-size="13.00" fill="#c2f0c2">Go Usecase | domain: identity | unit: monolith</text>
<text xml:space="preserve" text-anchor="start" x="1133.73" y="-385.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">核心用户档案与身份查询服务</text>
</g>
<!-- db_order_items -->
<g id="node3" class="node">
<title>db_order_items</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-172.67 248.32,-180 160.02,-180 71.72,-180 0,-172.67 0,-163.64 0,-163.64 0,-16.36 0,-16.36 0,-7.33 71.72,0 160.02,0 248.32,0 320.04,-7.33 320.04,-16.36 320.04,-16.36 320.04,-163.64 320.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-154.61 248.32,-147.27 160.02,-147.27 71.72,-147.27 0,-154.61 0,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="93.32" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:order_items</text>
<text xml:space="preserve" text-anchor="start" x="60.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="37.46" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table order_items managed by Atlas</text>
<text xml:space="preserve" text-anchor="start" x="95.41" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">migrations and sqlc</text>
</g>
<!-- db_orders -->
<g id="node4" class="node">
<title>db_orders</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-172.67 678.32,-180 590.02,-180 501.72,-180 430,-172.67 430,-163.64 430,-163.64 430,-16.36 430,-16.36 430,-7.33 501.72,0 590.02,0 678.32,0 750.04,-7.33 750.04,-16.36 750.04,-16.36 750.04,-163.64 750.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-154.61 678.32,-147.27 590.02,-147.27 501.72,-147.27 430,-154.61 430,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="547.77" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:orders</text>
<text xml:space="preserve" text-anchor="start" x="490.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="449.12" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table orders managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="562.09" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- bus -->
<g id="node5" class="node">
<title>bus</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="1180.02,-176 859.98,-176 859.98,-4 1180.02,-4 1180.02,-176"/>
<text xml:space="preserve" text-anchor="start" x="937.18" y="-111.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Domain Event Bus</text>
<text xml:space="preserve" text-anchor="start" x="968.33" y="-90.8" font-family="Arial" font-size="13.00" fill="#cbd5e1">runtime/go/events</text>
<text xml:space="preserve" text-anchor="start" x="899.52" y="-69.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">In&#45;process bus locally; swappable to</text>
<text xml:space="preserve" text-anchor="start" x="909.11" y="-51.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">NATS/Kafka in runtime/go/events</text>
</g>
<!-- db_users -->
<g id="node6" class="node">
<title>db_users</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M1610.02,-163.64C1610.02,-172.67 1538.3,-180 1450,-180 1361.7,-180 1289.98,-172.67 1289.98,-163.64 1289.98,-163.64 1289.98,-16.36 1289.98,-16.36 1289.98,-7.33 1361.7,0 1450,0 1538.3,0 1610.02,-7.33 1610.02,-16.36 1610.02,-16.36 1610.02,-163.64 1610.02,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M1610.02,-163.64C1610.02,-154.61 1538.3,-147.27 1450,-147.27 1361.7,-147.27 1289.98,-154.61 1289.98,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="1411.65" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:users</text>
<text xml:space="preserve" text-anchor="start" x="1350.66" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="1312.02" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table users managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="1422.07" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- web -->
<g id="node7" class="node">
<title>web</title>
<polygon fill="#0284c7" stroke="#0369a1" stroke-width="0" points="750.04,-815.2 430,-815.2 430,-635.2 750.04,-635.2 750.04,-815.2"/>
<text xml:space="preserve" text-anchor="start" x="501.66" y="-759" font-family="Arial" font-size="20.00" fill="#f0f9ff">Commerce Console</text>
<text xml:space="preserve" text-anchor="start" x="528.61" y="-735" font-family="Arial" font-size="20.00" fill="#f0f9ff">(React + Vite)</text>
<text xml:space="preserve" text-anchor="start" x="481.64" y="-714" font-family="Arial" font-size="13.00" fill="#b6ecf7">React 19, TypeScript, Connect&#45;Query</text>
<text xml:space="preserve" text-anchor="start" x="458.18" y="-692.4" font-family="Arial" font-size="15.00" fill="#b6ecf7">Type&#45;safe frontend built on @sf/runtime</text>
<text xml:space="preserve" text-anchor="start" x="483.19" y="-674.4" font-family="Arial" font-size="15.00" fill="#b6ecf7">and generated @commerce/sdk</text>
</g>
<!-- order_v1_orderservice&#45;&gt;user_v1_userservice -->
<g id="edge1" class="edge">
<title>order_v1_orderservice&#45;&gt;user_v1_userservice</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M749.76,-415C840.04,-415 952.9,-415 1044.8,-415"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="1044.57,-417.63 1052.07,-415 1044.57,-412.38 1044.57,-417.63"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="805.02,-418 805.02,-443 1000.02,-443 1000.02,-418 805.02,-418"/>
<text xml:space="preserve" text-anchor="start" x="805.02" y="-429" font-family="Arial" font-size="14.00" fill="#c9c9c9">InternalClient (in&#45;proc / RPC)</text>
</g>
<!-- order_v1_orderservice&#45;&gt;db_order_items -->
<g id="edge2" class="edge">
<title>order_v1_orderservice&#45;&gt;db_order_items</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M471.67,-325.1C413.38,-281.31 343.11,-228.53 284.07,-184.18"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="285.81,-182.21 278.24,-179.8 282.66,-186.4 285.81,-182.21"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="387.91,-240 387.91,-265 537.91,-265 537.91,-240 387.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="387.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- order_v1_orderservice&#45;&gt;db_orders -->
<g id="edge3" class="edge">
<title>order_v1_orderservice&#45;&gt;db_orders</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M590.02,-325.31C590.02,-283.82 590.02,-234.21 590.02,-191.35"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="592.65,-191.42 590.02,-183.92 587.4,-191.42 592.65,-191.42"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="590.02,-240 590.02,-265 740.02,-265 740.02,-240 590.02,-240"/>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- order_v1_orderservice&#45;&gt;bus -->
<g id="edge4" class="edge">
<title>order_v1_orderservice&#45;&gt;bus</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M708.37,-325.1C767.61,-280.6 839.22,-226.81 898.84,-182.02"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="900.34,-184.18 904.76,-177.58 897.18,-179.98 900.34,-184.18"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="817.91,-240 817.91,-265 850.91,-265 850.91,-240 817.91,-240"/>
<text xml:space="preserve" text-anchor="start" x="817.91" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">[...]</text>
</g>
<!-- user_v1_userservice&#45;&gt;bus -->
<g id="edge5" class="edge">
<title>user_v1_userservice&#45;&gt;bus</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M1161.5,-325.31C1135.1,-281.63 1103.3,-228.95 1076.5,-184.62"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="1078.93,-183.58 1072.85,-178.47 1074.42,-186.26 1078.93,-183.58"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="1123.4,-240 1123.4,-265 1288.4,-265 1288.4,-240 1123.4,-240"/>
<text xml:space="preserve" text-anchor="start" x="1123.4" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">emits UserCreatedEvent</text>
</g>
<!-- user_v1_userservice&#45;&gt;db_users -->
<g id="edge6" class="edge">
<title>user_v1_userservice&#45;&gt;db_users</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M1279.5,-325.31C1310.2,-283.12 1347,-232.53 1378.6,-189.18"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="1380.55,-190.96 1382.83,-183.34 1376.3,-187.88 1380.55,-190.96"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="1339.6,-240 1339.6,-265 1489.6,-265 1489.6,-240 1339.6,-240"/>
<text xml:space="preserve" text-anchor="start" x="1339.6" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- web&#45;&gt;order_v1_orderservice -->
<g id="edge7" class="edge">
<title>web&#45;&gt;order_v1_orderservice</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M590.02,-635.47C590.02,-616.89 590.02,-596.76 590.02,-576.48"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="592.65,-576.73 590.02,-569.23 587.4,-576.73 592.65,-576.73"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="590.02,-558.56 590.02,-600.56 726.02,-600.56 726.02,-558.56 590.02,-558.56"/>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-586.56" font-family="Arial" font-size="14.00" fill="#c9c9c9">ConnectRPC / REST</text>
<text xml:space="preserve" text-anchor="start" x="590.02" y="-569.76" font-family="Arial" font-size="14.00" fill="#c9c9c9">+ Protovalidate</text>
</g>
</g>
</svg>
`;case`index`:return`<?xml version="1.0" encoding="UTF-8" standalone="no"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN"
 "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">
<!-- Generated by graphviz version 16.1.0 (0)
 -->
<!-- Pages: 1 -->
<svg width="1640pt" height="1202pt"
 viewBox="0.00 0.00 1640.00 1202.00" xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink">
<g id="graph0" class="graph" transform="scale(1 1) rotate(0) translate(15.05 1187.05)">
<!-- user -->
<g id="node1" class="node">
<title>user</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="966.04,-1172 646,-1172 646,-992 966.04,-992 966.04,-1172"/>
<text xml:space="preserve" text-anchor="start" x="766.56" y="-1094" font-family="Arial" font-size="20.00" fill="#f8fafc">Operator</text>
<text xml:space="preserve" text-anchor="start" x="692.62" y="-1071" font-family="Arial" font-size="15.00" fill="#cbd5e1">Manages users and orders via the</text>
<text xml:space="preserve" text-anchor="start" x="725.57" y="-1053" font-family="Arial" font-size="15.00" fill="#cbd5e1">Commerce web console</text>
</g>
<!-- web -->
<g id="node2" class="node">
<title>web</title>
<polygon fill="#0284c7" stroke="#0369a1" stroke-width="0" points="751.04,-847 431,-847 431,-667 751.04,-667 751.04,-847"/>
<text xml:space="preserve" text-anchor="start" x="502.66" y="-790.8" font-family="Arial" font-size="20.00" fill="#f0f9ff">Commerce Console</text>
<text xml:space="preserve" text-anchor="start" x="529.61" y="-766.8" font-family="Arial" font-size="20.00" fill="#f0f9ff">(React + Vite)</text>
<text xml:space="preserve" text-anchor="start" x="482.64" y="-745.8" font-family="Arial" font-size="13.00" fill="#b6ecf7">React 19, TypeScript, Connect&#45;Query</text>
<text xml:space="preserve" text-anchor="start" x="459.18" y="-724.2" font-family="Arial" font-size="15.00" fill="#b6ecf7">Type&#45;safe frontend built on @sf/runtime</text>
<text xml:space="preserve" text-anchor="start" x="484.19" y="-706.2" font-family="Arial" font-size="15.00" fill="#b6ecf7">and generated @commerce/sdk</text>
</g>
<!-- docs -->
<g id="node3" class="node">
<title>docs</title>
<polygon fill="#6366f1" stroke="#4f46e5" stroke-width="0" points="1181.02,-847 860.98,-847 860.98,-667 1181.02,-667 1181.02,-847"/>
<text xml:space="preserve" text-anchor="start" x="946.54" y="-790.8" font-family="Arial" font-size="20.00" fill="#eef2ff">Commerce Docs</text>
<text xml:space="preserve" text-anchor="start" x="951.54" y="-766.8" font-family="Arial" font-size="20.00" fill="#eef2ff">(Astro Starlight)</text>
<text xml:space="preserve" text-anchor="start" x="934.3" y="-745.8" font-family="Arial" font-size="13.00" fill="#c7d2fe">Astro Starlight, Scalar, LikeC4</text>
<text xml:space="preserve" text-anchor="start" x="890.52" y="-724.2" font-family="Arial" font-size="15.00" fill="#c7d2fe">Scalar OpenAPI 3.1, LikeC4 views, tbls</text>
<text xml:space="preserve" text-anchor="start" x="927.62" y="-706.2" font-family="Arial" font-size="15.00" fill="#c7d2fe">ERD, specs, and AI Context</text>
</g>
<!-- gateway -->
<g id="node4" class="node">
<title>gateway</title>
<polygon fill="#428a4f" stroke="#2d5d39" stroke-width="0" points="965.04,-505 645,-505 645,-325 965.04,-325 965.04,-505"/>
<text xml:space="preserve" text-anchor="start" x="670.77" y="-436.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Connect + Vanguard Gateway</text>
<text xml:space="preserve" text-anchor="start" x="721.19" y="-415.8" font-family="Arial" font-size="13.00" fill="#c2f0c2">Go, connect&#45;go v2, vanguard</text>
<text xml:space="preserve" text-anchor="start" x="669.55" y="-394.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">Exposes ConnectRPC v2, gRPC, gRPC&#45;</text>
<text xml:space="preserve" text-anchor="start" x="697.47" y="-376.2" font-family="Arial" font-size="15.00" fill="#c2f0c2">Web, and REST/JSON on :8080</text>
</g>
<!-- db_order_items -->
<g id="node5" class="node">
<title>db_order_items</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-172.67 248.32,-180 160.02,-180 71.72,-180 0,-172.67 0,-163.64 0,-163.64 0,-16.36 0,-16.36 0,-7.33 71.72,0 160.02,0 248.32,0 320.04,-7.33 320.04,-16.36 320.04,-16.36 320.04,-163.64 320.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M320.04,-163.64C320.04,-154.61 248.32,-147.27 160.02,-147.27 71.72,-147.27 0,-154.61 0,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="93.32" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:order_items</text>
<text xml:space="preserve" text-anchor="start" x="60.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="37.46" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table order_items managed by Atlas</text>
<text xml:space="preserve" text-anchor="start" x="95.41" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">migrations and sqlc</text>
</g>
<!-- db_orders -->
<g id="node6" class="node">
<title>db_orders</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-172.67 678.32,-180 590.02,-180 501.72,-180 430,-172.67 430,-163.64 430,-163.64 430,-16.36 430,-16.36 430,-7.33 501.72,0 590.02,0 678.32,0 750.04,-7.33 750.04,-16.36 750.04,-16.36 750.04,-163.64 750.04,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M750.04,-163.64C750.04,-154.61 678.32,-147.27 590.02,-147.27 501.72,-147.27 430,-154.61 430,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="547.77" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:orders</text>
<text xml:space="preserve" text-anchor="start" x="490.68" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="449.12" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table orders managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="562.09" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- db_users -->
<g id="node7" class="node">
<title>db_users</title>
<path fill="#a35829" stroke="#7e451d" stroke-width="2" d="M1180.02,-163.64C1180.02,-172.67 1108.3,-180 1020,-180 931.7,-180 859.98,-172.67 859.98,-163.64 859.98,-163.64 859.98,-16.36 859.98,-16.36 859.98,-7.33 931.7,0 1020,0 1108.3,0 1180.02,-7.33 1180.02,-16.36 1180.02,-16.36 1180.02,-163.64 1180.02,-163.64"/>
<path fill="none" stroke="#7e451d" stroke-width="2" d="M1180.02,-163.64C1180.02,-154.61 1108.3,-147.27 1020,-147.27 931.7,-147.27 859.98,-154.61 859.98,-163.64"/>
<text xml:space="preserve" text-anchor="start" x="981.65" y="-111.8" font-family="Arial" font-size="20.00" fill="#ffe0c2">db:users</text>
<text xml:space="preserve" text-anchor="start" x="920.66" y="-90.8" font-family="Arial" font-size="13.00" fill="#f9b27c">SQLite (local) / PostgreSQL (prod)</text>
<text xml:space="preserve" text-anchor="start" x="882.02" y="-69.2" font-family="Arial" font-size="15.00" fill="#f9b27c">Table users managed by Atlas migrations</text>
<text xml:space="preserve" text-anchor="start" x="992.07" y="-51.2" font-family="Arial" font-size="15.00" fill="#f9b27c">and sqlc</text>
</g>
<!-- bus -->
<g id="node8" class="node">
<title>bus</title>
<polygon fill="#64748b" stroke="#475569" stroke-width="0" points="1610.02,-176 1289.98,-176 1289.98,-4 1610.02,-4 1610.02,-176"/>
<text xml:space="preserve" text-anchor="start" x="1367.18" y="-111.8" font-family="Arial" font-size="20.00" fill="#f8fafc">Domain Event Bus</text>
<text xml:space="preserve" text-anchor="start" x="1398.33" y="-90.8" font-family="Arial" font-size="13.00" fill="#cbd5e1">runtime/go/events</text>
<text xml:space="preserve" text-anchor="start" x="1329.52" y="-69.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">In&#45;process bus locally; swappable to</text>
<text xml:space="preserve" text-anchor="start" x="1339.11" y="-51.2" font-family="Arial" font-size="15.00" fill="#cbd5e1">NATS/Kafka in runtime/go/events</text>
</g>
<!-- user&#45;&gt;web -->
<g id="edge1" class="edge">
<title>user&#45;&gt;web</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M727.83,-992.27C712.23,-972.95 696.51,-952.23 683.02,-932 667.15,-908.2 651.82,-881.36 638.37,-856.01"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="640.72,-854.85 634.91,-849.43 636.08,-857.29 640.72,-854.85"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="683.02,-907 683.02,-932 846.02,-932 846.02,-907 683.02,-907"/>
<text xml:space="preserve" text-anchor="start" x="683.02" y="-918" font-family="Arial" font-size="14.00" fill="#c9c9c9">Manages users &amp; orders</text>
</g>
<!-- user&#45;&gt;docs -->
<g id="edge2" class="edge">
<title>user&#45;&gt;docs</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M865.05,-992.31C893.32,-949.85 927.23,-898.9 956.21,-855.37"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="958.29,-856.99 960.25,-849.29 953.91,-854.08 958.29,-856.99"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="920,-907 920,-932 1139,-932 1139,-907 920,-907"/>
<text xml:space="preserve" text-anchor="start" x="920" y="-918" font-family="Arial" font-size="14.00" fill="#c9c9c9">Explores API &amp; architecture docs</text>
</g>
<!-- web&#45;&gt;gateway -->
<g id="edge3" class="edge">
<title>web&#45;&gt;gateway</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M641.32,-667.27C660.19,-634.79 682.12,-597.95 703.02,-565 713.77,-548.05 725.52,-530.26 737.11,-513.11"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="739.04,-514.94 741.07,-507.26 734.69,-512 739.04,-514.94"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="703.02,-565 703.02,-607 839.02,-607 839.02,-565 703.02,-565"/>
<text xml:space="preserve" text-anchor="start" x="703.02" y="-593" font-family="Arial" font-size="14.00" fill="#c9c9c9">ConnectRPC / REST</text>
<text xml:space="preserve" text-anchor="start" x="703.02" y="-576.2" font-family="Arial" font-size="14.00" fill="#c9c9c9">+ Protovalidate</text>
</g>
<!-- docs&#45;&gt;gateway -->
<g id="edge4" class="edge">
<title>docs&#45;&gt;gateway</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M964.55,-667.11C934.6,-619.97 897.74,-561.95 867,-513.56"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="869.39,-512.43 863.15,-507.51 864.96,-515.25 869.39,-512.43"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="926,-573.5 926,-598.5 1113,-598.5 1113,-573.5 926,-573.5"/>
<text xml:space="preserve" text-anchor="start" x="926" y="-584.5" font-family="Arial" font-size="14.00" fill="#c9c9c9">Scalar Try&#45;It&#45;Out REST calls</text>
</g>
<!-- gateway&#45;&gt;db_order_items -->
<g id="edge5" class="edge">
<title>gateway&#45;&gt;db_order_items</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M645.17,-333.95C549.39,-285.99 427.69,-225.04 330.14,-176.19"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="331.37,-173.87 323.49,-172.86 329.02,-178.56 331.37,-173.87"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="501.86,-240 501.86,-265 651.86,-265 651.86,-240 501.86,-240"/>
<text xml:space="preserve" text-anchor="start" x="501.86" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- gateway&#45;&gt;db_orders -->
<g id="edge6" class="edge">
<title>gateway&#45;&gt;db_orders</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M745.99,-325.31C717.96,-283.2 684.37,-232.74 655.55,-189.45"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="657.87,-188.2 651.54,-183.41 653.5,-191.11 657.87,-188.2"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="703.97,-240 703.97,-265 853.97,-265 853.97,-240 703.97,-240"/>
<text xml:space="preserve" text-anchor="start" x="703.97" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- gateway&#45;&gt;db_users -->
<g id="edge7" class="edge">
<title>gateway&#45;&gt;db_users</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M864.05,-325.31C892.08,-283.2 925.67,-232.74 954.49,-189.45"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="956.54,-191.11 958.5,-183.41 952.17,-188.2 956.54,-191.11"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="918.97,-240 918.97,-265 1068.97,-265 1068.97,-240 918.97,-240"/>
<text xml:space="preserve" text-anchor="start" x="918.97" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">sqlc compiled queries</text>
</g>
<!-- gateway&#45;&gt;bus -->
<g id="edge8" class="edge">
<title>gateway&#45;&gt;bus</title>
<path fill="none" stroke="#8d8d8d" stroke-width="2" stroke-dasharray="5,2" d="M964.87,-333.95C1060.9,-285.85 1183,-224.7 1280.7,-175.78"/>
<polygon fill="#8d8d8d" stroke="#8d8d8d" stroke-width="2" points="1281.86,-178.14 1287.39,-172.43 1279.51,-173.44 1281.86,-178.14"/>
<polygon fill="#18191b" fill-opacity="0.627451" stroke="none" points="1146.9,-240 1146.9,-265 1179.9,-265 1179.9,-240 1146.9,-240"/>
<text xml:space="preserve" text-anchor="start" x="1146.9" y="-251" font-family="Arial" font-size="14.00" fill="#c9c9c9">[...]</text>
</g>
</g>
</svg>
`;default:throw Error(`Unknown viewId: `+e)}};export{e as dotSource,t as svgSource};