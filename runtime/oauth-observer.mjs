import { channel } from 'node:diagnostics_channel';

export function endpointID(host, path, method) {
  if (method !== 'POST' || typeof host !== 'string' || typeof path !== 'string') return '';
  const h = host.toLowerCase().replace(/:443$/, '');
  // No query strings are logged. Match fixed paths only.
  const p = path.split('?')[0];
  if (h === 'www.googleapis.com' && p === '/oauth2/v4/token') return 'token-v4';
  if (h === 'oauth2.googleapis.com' && p === '/token') return 'token-standard';
  return '';
}
const errorCodes = new Set(['ETIMEDOUT','ECONNREFUSED','ECONNRESET','ENOTFOUND','EAI_AGAIN','UND_ERR_CONNECT_TIMEOUT','UND_ERR_HEADERS_TIMEOUT','UND_ERR_SOCKET','CERT_HAS_EXPIRED','UNABLE_TO_VERIFY_LEAF_SIGNATURE','DEPTH_ZERO_SELF_SIGNED_CERT','ERR_TLS_CERT_ALTNAME_INVALID']);
export function observation(endpoint, status, code) {
  if (!['token-v4','token-standard'].includes(endpoint)) return null;
  if (Number.isInteger(status) && status >= 100 && status <= 599) return {event:'manager.oauth.transport',endpoint,status};
  return {event:'manager.oauth.transport',endpoint,code:errorCodes.has(code)?code:'NETWORK_ERROR'};
}
export function installObserver(emit = value => process.stderr.write(JSON.stringify(value)+'\n')) {
  const subscriptions=[];
  function sub(name, fn) {
    const c=channel(name);
    const handler=value=>{try{fn(value)}catch{/* diagnostics must never disrupt OAuth */}};
    c.subscribe(handler); subscriptions.push(()=>c.unsubscribe(handler));
  }
  function output(endpoint,status,code) {const v=observation(endpoint,status,code);if(v)emit(v);}
  function httpID(request) {if(request?.protocol!=='https:')return '';return endpointID(request?.getHeader?.('host') ?? request?.host,request?.path,request?.method);}
  function undiciID(request) {
    if(typeof request?.origin!=='string') return '';
    const u=new URL(request.origin);if(u.protocol!=='https:')return '';
    return endpointID(u.host,request.path,request.method);
  }
  sub('http.client.response.finish',({request,response})=>output(httpID(request),response?.statusCode));
  sub('http.client.request.error',({request,error})=>output(httpID(request),undefined,error?.code));
  sub('undici:request:headers',({request,response})=>output(undiciID(request),response?.statusCode));
  sub('undici:request:error',({request,error})=>output(undiciID(request),undefined,error?.code));
  return ()=>subscriptions.forEach(fn=>fn());
}
