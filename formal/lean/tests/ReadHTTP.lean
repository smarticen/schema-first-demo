import SfCore.ReadHTTP

/-! Run with `lake env lean tests/ReadHTTP.lean`. The fixture keeps the fields
    read by the HTTP audit and the route rows observed from Kratos v3. -/
open Lean SfCore

namespace ReadHTTPTest

-- Small length-delimited wire fixtures. All message lengths fit in two bytes.
private def sized (b : ByteArray) : ByteArray :=
  let n := b.size
  let len := if n < 128 then #[n.toUInt8] else #[(128 + n%128).toUInt8, (n/128).toUInt8]
  ByteArray.mk len ++ b

private def field (n : Nat) (b : ByteArray) : ByteArray :=
  ByteArray.mk #[(8*n + 2).toUInt8] ++ sized b

private def text (n : Nat) (s : String) := field n s.toUTF8

private def packed (b : ByteArray) : Protobuf.Bytes :=
  ⟨b.size, b.data.foldr (fun byte acc => byte.toNat + 256*acc) 0⟩

private def method (name : String) (rule : ByteArray := ByteArray.empty)
    (upload : Bool := false) : ByteArray :=
  -- google.api.http (72295728), wire type 2
  let opt := if rule.isEmpty then ByteArray.empty else
    field 4 (ByteArray.mk #[130, 211, 228, 147, 2] ++ sized rule)
  field 2 (text 1 name ++ opt ++ if upload then ByteArray.mk #[40,1] else ByteArray.empty)

private def image (rpc : ByteArray) : Protobuf.Image :=
  [⟨[packed (text 1 "route.proto"), packed (text 2 "route.v1"),
      packed (field 6 (text 1 "RouteService" ++ rpc))], []⟩]

private def site : Translation.Site := ⟨"route.v1.RouteService", true, true, false, "app",
  ["Read","Upload"], [], 1, 1, "", "", 0, 0, 0, 0, false, false, "", false, 0, false, 0⟩

private def route (verb path pattern matched : String) := Json.mkObj [
  ("Method", verb), ("Path", path), ("Pattern", pattern), ("Matched", matched)]

private def check (rpc : ByteArray) (http : List Json) (connect := false) : Bool :=
  let grpc := Json.mkObj [(site.name, Json.mkObj [("Metadata", "route.proto")])]
  let j := Json.mkObj [("GRPC", grpc), ("HTTP", Json.arr http.toArray)]
  (ReadHTTP.check j connect (image rpc) ["route.proto"] ⟨[site],0⟩).isOk

private def primary := text 2 "/v1/{name=projects/*/books/*}:read"
private def extra := field 11 (text 2 "/v1/{name=archives/**}") ++
    field 11 (text 2 "/v1/regions/{zone}/books/{id}/") ++
    field 11 (field 8 (text 1 "HEAD" ++ text 2 "/"))
private def rpc := method "Read" (primary ++ extra) ++ method "Upload" (text 4 "/v1/upload") true

private def rows := [
  route "GET" "/v1/{name:archives/.*}" "^/v1/(?P<v0>archives/.*)[/]?$" "",
  route "GET" "/v1/regions/{zone}/books/{id}" "^/v1/regions/(?P<v0>[^/]+)/books/(?P<v1>[^/]+)[/]?$" "",
  route "HEAD" "/" "^[/]?$" "/",
  route "GET" "/v1/{name:projects/[^/]+/books/[^/]+}:read" "^/v1/(?P<v0>projects/[^/]+/books/[^/]+):read[/]?$" "",
  route "GET" "/v1/upload" "^/v1/upload[/]?$" "/v1/upload"]

private def fetch := route "POST" "/rpc/route.v1.RouteService/Read"
  "^/rpc/route\\.v1\\.RouteService/Read[/]?$" "/rpc/route.v1.RouteService/Read"

#guard check rpc rows
#guard check rpc (fetch :: rows) true
#guard !(check rpc rows true)
#guard !(check rpc (fetch :: rows))
#guard !(check rpc rows.tail)
#guard !(check rpc (rows ++ rows))
#guard !(check rpc (rows.set 0 (route "GET" "/other" "^/other[/]?$" "/other")))
#guard !(check rpc (rows.set 1 (rows[1]!.setObjVal! "Pattern" "^/v1/.*$")))
#guard !(check rpc (rows.set 4 (rows[4]!.setObjVal! "Matched" "/v1/{id}")))
#guard !(check rpc (rows.set 4 (rows[4]!.setObjVal! "Method" "POST")))

private def listItems := method "Read" (text 2 "/v1/items/{id}" ++ field 11 (text 2 "/v1/items/list"))
private def listRoute := route "GET" "/v1/items/list" "^/v1/items/list[/]?$" "/v1/items/list"
private def itemRoute := route "GET" "/v1/items/{id}" "^/v1/items/(?P<v0>[^/]+)[/]?$" ""
#guard check listItems [listRoute, itemRoute]
#guard !(check listItems [itemRoute, listRoute])
#guard !(check (method "Read" (text 2 "/v1/items/{id}" ++ field 11 (text 2 "/v1/items/list" ++ extra)))
  [listRoute, itemRoute])
#guard !(check (method "Read" (text 2 "/v1/items/list" ++ text 3 "/v1/items/list")) [listRoute])
#guard !(check (method "Read" (text 2 "/v1/items/{id}" ++ field 11 (text 2 "/v1/items/{key}")))
  [itemRoute, itemRoute.setObjVal! "Path" "/v1/items/{key}"])

private def mutations := method "Read" (text 3 "/v1/items" ++
  field 11 (text 4 "/v1/items") ++ field 11 (text 5 "/v1/items") ++ field 11 (text 6 "/v1/items"))
#guard check mutations (["PUT","POST","DELETE","PATCH"].map
  (fun v => route v "/v1/items" "^/v1/items[/]?$" "/v1/items"))

#guard check (method "Read" (text 3 "/v1/items/{item.id}"))
  [route "PUT" "/v1/items/{item.id}" "^/v1/items/(?P<v0>[^/]+)[/]?$" ""]

-- An absent HTTP option produces no REST route. An unbound unary RPC
-- can still have a Connect adapter. An internal-only server reports nil.
#guard check (method "Read") []
#guard check (method "Read") [fetch] true
#guard !(check (method "Read") rows)
#guard (ReadHTTP.check (Json.mkObj [("GRPC", Json.mkObj []), ("HTTP", Json.null)]) false
  (image rpc) ["route.proto"] ⟨[{site with hidden := true}],0⟩).isOk
#guard (ReadHTTP.check (Json.mkObj [("GRPC", Json.mkObj []), ("HTTP", Json.null)]) false
  (image ByteArray.empty) ["route.proto"] ⟨[{site with hidden := true, methods := []}],0⟩).isOk
#guard (ReadHTTP.check (Json.mkObj [("GRPC", Json.mkObj []), ("HTTP", Json.null)]) true
  (image rpc) ["route.proto"] ⟨[{site with hosted := false}],0⟩).isOk

end ReadHTTPTest
