// Isolated loopback fixture for the SAML -> LDAP integration test.
// Use only on a fresh Keycloak instance with test-realm.json imported.
const host = 'http://127.0.0.1:58082';
const source = host + '/realms/directory';
const broker = host + '/realms/training-test';
const consumer = broker + '/broker/staff/endpoint';
const login = await fetch(host + '/realms/master/protocol/openid-connect/token', {
  method: 'POST',
  body: new URLSearchParams({
    client_id: 'admin-cli', grant_type: 'password',
    username: 'local-admin', password: 'local-only-dev',
  }),
});
if (!login.ok) throw new Error('Cannot access the test broker');
const headers = { Authorization: 'Bearer ' + (await login.json()).access_token, 'Content-Type':'application/json' };
async function admin(path, body) {
  const res = await fetch(host + '/admin/realms' + path, {
    headers, method: body ? 'POST' : 'GET', body: JSON.stringify(body),
  });
  if (!res.ok && res.status !== 409) throw new Error(path + ' ' + res.status + ' ' + await res.text());
  if (!body) return res.json();
}
await admin('', {realm:'directory', enabled:true, sslRequired:'none'});
const realm = await admin('/directory');
await admin('/directory/components', {
  name: 'staff', providerId: 'ldap', providerType: 'org.keycloak.storage.UserStorageProvider',
  parentId: realm.id, config: {
    enabled:['true'], priority:['0'], vendor:['other'], connectionUrl:['ldap://lms-check-ldap:389'],
    usersDn:['ou=staff,dc=example,dc=org'], authType:['simple'], bindDn:['cn=admin,dc=example,dc=org'],
    bindCredential:['test-directory'], editMode:['READ_ONLY'], importEnabled:['true'],
    usernameLDAPAttribute:['uid'], rdnLDAPAttribute:['uid'], uuidLDAPAttribute:['entryUUID'],
    userObjectClasses:['inetOrgPerson'], searchScope:['1'], pagination:['true'],
  },
});
const staff = await admin('/directory/users?username=directory-user');
if (staff[0]?.email !== 'directory@example.org' || !staff[0].federationLink) throw new Error('LDAP user not found');
await admin('/directory/clients', {
  clientId: broker, protocol:'saml', enabled:true, redirectUris:[consumer],
  attributes:{
    'saml.assertion.signature':'true', 'saml.server.signature':'true', 'saml.client.signature':'false',
    'saml_name_id_format':'email', 'saml_force_name_id_format':'true',
    'saml_assertion_consumer_url_post': consumer,
  },
  protocolMappers: [['email','email'],['firstName','givenName'],['lastName','surname']].map(([property, name]) => ({
    name, protocol:'saml', protocolMapper:'saml-user-property-mapper',
    config:{'user.attribute':property,'attribute.name':name,'attribute.nameformat':'Basic'},
  })),
});
const { keys } = await admin('/directory/keys');
const cert = keys.find(k => k.algorithm==='RS256' && k.status==='ACTIVE' && k.use==='SIG')?.certificate;
if (!cert) throw new Error('Missing signing certificate');
await admin('/training-test/identity-provider/instances', {
  alias:'staff', displayName:'Staff directory', providerId:'saml', enabled:true, trustEmail:true,
  config:{
    entityId:broker, idpEntityId:source, singleSignOnServiceUrl:source+'/protocol/saml',
    nameIDPolicyFormat:'urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress',
    principalType:'SUBJECT', postBindingAuthnRequest:'true', postBindingResponse:'true',
    validateSignature:'true', signingCertificate:cert, wantAuthnRequestsSigned:'false',
    wantAssertionsSigned:'true', syncMode:'IMPORT',
  },
});
for (const [attribute, field] of [['email','email'], ['givenName','firstName'], ['surname','lastName']]) {
  await admin('/training-test/identity-provider/instances/staff/mappers',{
    name:field, identityProviderAlias:'staff', identityProviderMapper:'saml-user-attribute-idp-mapper',
    config:{'attribute.name':attribute,'user.attribute':field,syncMode:'INHERIT'},
  });
}
console.log('Ready for the federated sign-in test');
