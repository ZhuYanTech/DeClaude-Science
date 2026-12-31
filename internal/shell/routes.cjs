
// All routes use Science's session pre-handler and CSRF checks.
module.exports.routes = function routes(server, preHandler) {
  server.post('/api/preferences/choose-folder', {preHandler}, pickFolder);
  for (const [name, endpoint] of [['models', 'settings'], ['updates', 'updates']]) {
    server.post('/api/preferences/declaude-' + name, {preHandler, bodyLimit: 32768}, async (req, reply) => {
      reply.header('Cache-Control', 'no-store');
      if (req.headers.origin !== 'http://' + req.headers.host ||
          !/^application\/json(?:;|$)/i.test(req.headers['content-type'] || '')) {
        return reply.code(403).send({detail: 'Open preferences from workspace settings.'});
      }
      try {
        const response = await require('./local-runtime.cjs').manage(req.body, endpoint);
        return reply.code(response.status).send(await response.json());
      } catch {
        return reply.code(503).send({detail: 'Reopen DeClaude Science to reconnect to settings.'});
      }
    });
  }
};
