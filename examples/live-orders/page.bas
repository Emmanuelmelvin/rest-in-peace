' page.bas — the single HTML page served at GET /. It shows the live order board.
' The page uses single quotes so it fits in BASIC strings, and textContent so order data is never parsed as HTML.
EXPORT FUNCTION Page() AS STRING
  LET h = "<!doctype html><html><head><meta charset='utf-8'><title>Live Orders</title>"
  h = h & "<style>body{font-family:sans-serif;max-width:32rem;margin:2rem auto}li{padding:.25rem 0}#state{color:#888}</style>"
  h = h & "</head><body><h1>Live Orders</h1><p id='state'>connecting...</p>"
  h = h & "<form id='f'><input id='item' placeholder='item' required> "
  h = h & "<input id='qty' type='number' min='1' max='100' value='1'> <button>Place order</button></form>"
  h = h & "<ul id='list'></ul><script>"
  h = h & "var list=document.getElementById('list'),state=document.getElementById('state');"
  h = h & "function add(o){var li=document.createElement('li');li.textContent=o.quantity+' x '+o.item+' ['+o.status+']';list.prepend(li);}"
  h = h & "var es=new EventSource('/orders/live');"
  h = h & "es.onopen=function(){state.textContent='live';};"
  h = h & "es.onerror=function(){state.textContent='reconnecting...';};"
  h = h & "es.addEventListener('snapshot',function(e){list.textContent='';JSON.parse(e.data).reverse().forEach(add);});"
  h = h & "es.addEventListener('order',function(e){add(JSON.parse(e.data));});"
  h = h & "document.getElementById('f').addEventListener('submit',function(ev){ev.preventDefault();"
  h = h & "fetch('/orders',{method:'POST',headers:{'content-type':'application/json'},"
  h = h & "body:JSON.stringify({item:document.getElementById('item').value,quantity:Number(document.getElementById('qty').value)})});"
  h = h & "document.getElementById('item').value='';});"
  h = h & "</script></body></html>"
  RETURN h
END FUNCTION
