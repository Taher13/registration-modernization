require "json"
require "active_support/testing/time_helpers"

# Runs corpus deals through the Rails rules exactly as POST /registration would, without
# calling the external services, and returns the packet and the submissions Rails would send.
module Characterization
  extend ActiveSupport::Testing::TimeHelpers

  REPO = File.expand_path("../..", __dir__)

  module_function

  def corpus_files(jurisdiction)
    Dir[File.join(REPO, "corpus", jurisdiction.downcase, "*.jsonl")].sort_by { |f| [File.basename(f) == "base.jsonl" ? 0 : 1, f] }
  end

  def corpus(jurisdiction)
    corpus_files(jurisdiction).flat_map { |file| read_jsonl(file) }
  end

  def golden_path(jurisdiction)
    File.join(REPO, "golden", jurisdiction.downcase, "golden.jsonl")
  end

  def golden(jurisdiction)
    read_jsonl(golden_path(jurisdiction))
  end

  def read_jsonl(file)
    File.readlines(file).filter_map do |line|
      line = line.strip
      next if line.empty? || line.start_with?("#", "//")

      JSON.parse(line)
    end
  end

  def run(deal_line)
    result = nil
    ActiveRecord::Base.transaction(requires_new: true) do
      result = run_in_transaction(deal_line)
      raise ActiveRecord::Rollback
    end
    result
  end

  def run_in_transaction(deal_line)
    attrs = deal_line.except("fake_now").with_indifferent_access
    region = DealerRegion.find_or_create_by!(code: "characterization") { |r| r.name = "Characterization" }
    travel_to(Time.iso8601(deal_line.fetch("fake_now"))) do
      intake = DealIntake.call(attrs, region: region)
      return canonical("deal_id" => attrs[:deal_id], "intake_errors" => intake.errors) unless intake.success?

      deal = intake.deal
      Array(attrs[:co_owners]).each { |name| deal.co_owners.create!(full_name: name) }
      deal.reload
      packet = deal.create_registration_packet!(deal.rules.packet_attributes)
      submissions = deal.rules.submissions_for(packet).map do |s|
        { "service" => s[:service], "path" => s[:path],
          "idempotency_key" => "#{deal.deal_number}:#{s[:kind]}", "body" => s[:payload] }
      end
      canonical("deal_id" => deal.deal_number, "packet" => packet.as_packet_json, "submissions" => submissions)
    end
  end

  def canonical(value)
    deep_sort(JSON.parse(JSON.generate(value)))
  end

  def deep_sort(value)
    case value
    when Hash then value.keys.sort.to_h { |k| [k, deep_sort(value[k])] }
    when Array then value.map { |v| deep_sort(v) }
    else value
    end
  end
end
