# Requests can carry X-Fake-Now, which moves the process clock for the duration of the request,
# so each worker serves one request at a time. Scale with WEB_CONCURRENCY instead of threads.
threads_count = ENV.fetch("RAILS_MAX_THREADS") { 1 }
threads threads_count, threads_count

rails_env = ENV.fetch("RAILS_ENV") { "development" }
worker_count = Integer(ENV.fetch("WEB_CONCURRENCY") { 0 })
if worker_count > 0
  workers worker_count
  preload_app!
end

port ENV.fetch("PORT") { 3000 }
environment rails_env
pidfile ENV.fetch("PIDFILE") { "tmp/pids/server.pid" }
