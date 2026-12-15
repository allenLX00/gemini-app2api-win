import { test } from 'node:test';
import assert from 'node:assert/strict';
import { channel } from 'node:diagnostics_channel';
import { endpointID, observation, installObserver } from './oauth-observer.mjs';

test('strict fixed endpoint and metadata allowlist', () => {
 assert.equal(endpointID('www.googleapis.com:443','/oauth2/v4/token?code=SECRET','POST'),'token-v4');
 for(const host of ['www.googleapis.com.evil','www.googleapis.com:80','evil']) assert.equal(endpointID(host,'/oauth2/v4/token','POST'),'');
 assert.equal(endpointID('www.googleapis.com','/oauth2/v4/token','GET'),'');
 assert.equal(observation('SECRET',200),null);
 assert.deepEqual(observation('token-v4',undefined,'SECRET'),{event:'manager.oauth.transport',endpoint:'token-v4',code:'NETWORK_ERROR'});
});
test('diagnostic subscriptions emit only allowlisted metadata, never headers or bodies', () => {
 const events=[]; const close=installObserver(v=>events.push(v));
 const request={protocol:'https:',host:'www.googleapis.com',path:'/oauth2/v4/token?code=SECRET',method:'POST',getHeader:()=> 'www.googleapis.com',headers:{Authorization:'SECRET'},body:'SECRET'};
 channel('http.client.response.finish').publish({request,response:{statusCode:400,body:'SECRET'}});
 channel('http.client.request.error').publish({request,error:{code:'ECONNREFUSED',message:'SECRET'}});
 channel('undici:request:headers').publish({request:{origin:'https://oauth2.googleapis.com',path:'/token',method:'POST',body:'SECRET'},response:{statusCode:401}});
 channel('undici:request:error').publish({request:{origin:'https://oauth2.googleapis.com',path:'/token',method:'POST'},error:{code:'SECRET'}});
 channel('http.client.response.finish').publish({request:{...request,protocol:'http:'},response:{statusCode:200}});
 channel('undici:request:headers').publish({request:{origin:'https://evil.example',path:'/token',method:'POST'},response:{statusCode:200}});
 close(); channel('http.client.response.finish').publish({request,response:{statusCode:200}});
 assert.deepEqual(events,[{event:'manager.oauth.transport',endpoint:'token-v4',status:400},{event:'manager.oauth.transport',endpoint:'token-v4',code:'ECONNREFUSED'},{event:'manager.oauth.transport',endpoint:'token-standard',status:401},{event:'manager.oauth.transport',endpoint:'token-standard',code:'NETWORK_ERROR'}]);
 assert.ok(!JSON.stringify(events).includes('SECRET'));
});
