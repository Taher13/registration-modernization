require "active_support/core_ext/integer/time"

Rails.application.configure do
  config.enable_reloading = ENV.fetch("RAILS_ENABLE_RELOADING", "true") == "true"
  config.eager_load = !config.enable_reloading

  config.consider_all_requests_local = true
  config.server_timing = true

  config.action_controller.perform_caching = false
  config.cache_store = :null_store

  config.active_support.deprecation = :log
  config.active_support.disallowed_deprecation = :raise
  config.active_support.disallowed_deprecation_warnings = []

  config.active_record.migration_error = :page_load
  config.active_record.verbose_query_logs = false

  config.log_level = ENV.fetch("RAILS_LOG_LEVEL", "info")
  if ENV["RAILS_LOG_TO_STDOUT"].present?
    config.logger = ActiveSupport::TaggedLogging.new(ActiveSupport::Logger.new($stdout))
  end

  config.hosts.clear
  config.action_controller.raise_on_missing_callback_actions = true
end
