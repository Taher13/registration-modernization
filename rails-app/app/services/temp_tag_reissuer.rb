class TempTagReissuer
  class NotEligible < StandardError; end

  def initialize(deal)
    @deal = deal
  end

  def call
    packet = deal.registration_packet
    raise NotEligible, "no temporary tag on this deal" unless packet&.issue_temp_tag?

    days = packet.temp_tag["valid_days"]
    issued_on = Date.current
    sequence = deal.temp_tags.count

    submission = deal.submissions.create!(
      kind: "temp_tag",
      service: "dmv",
      path: "/temp-tags",
      idempotency_key: "#{deal.deal_number}:temp_tag_reissue:#{sequence}",
      payload: {
        "deal_id" => deal.deal_number,
        "jurisdiction" => packet.jurisdiction,
        "vin" => deal.vin,
        "issued_on" => issued_on.iso8601,
        "expires_on" => (issued_on + days).iso8601,
        "valid_days" => days,
        "reissue" => true
      }
    )
    SubmissionDispatcher.new(deal).dispatch(submission)
    deal.temp_tags.reload.last
  end

  private

  attr_reader :deal
end
