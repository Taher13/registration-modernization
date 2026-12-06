# Branch coverage for spec runs and for a server run under a replayed corpus.
require "simplecov"

SimpleCov.start "rails" do
  enable_coverage :branch
  primary_coverage :branch
  coverage_dir ENV.fetch("COVERAGE_DIR", "coverage")
  command_name ENV.fetch("COVERAGE_COMMAND", "rspec")
  add_filter "/spec/"
  add_filter "/config/"
  add_filter "/db/"
  add_group "Jurisdiction rules", "app/rules"
end
