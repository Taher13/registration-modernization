# Branch coverage of one jurisdiction's rules from the existing specs only (no characterization
# spec), loaded by `make baseline-coverage J=<j>` with `rspec -r` before the app boots.
require "simplecov"

jurisdiction = ENV.fetch("BASELINE_JURISDICTION").downcase
rails_root = File.expand_path("..", __dir__)
abort "unknown jurisdiction #{jurisdiction}" unless File.exist?(File.join(rails_root, "app/rules/jurisdictions/#{jurisdiction}.rb"))
tracked = %W[app/rules/jurisdictions/base.rb app/rules/jurisdictions/#{jurisdiction}.rb].map { |f| File.join(rails_root, f) }

SimpleCov.root rails_root
SimpleCov.coverage_dir ENV.fetch("BASELINE_COVERAGE_DIR")
SimpleCov.command_name "baseline-#{jurisdiction}"
SimpleCov.start do
  enable_coverage :branch
  primary_coverage :branch
  track_files "app/rules/jurisdictions/{base,#{jurisdiction}}.rb"
  add_filter { |src| !tracked.include?(src.filename) }
end
