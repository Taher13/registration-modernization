class SubmissionDispatcher
  CLIENTS = {
    "dmv" => DmvGateway,
    "elt" => EltClient,
    "ppsa" => PpsaClient
  }.freeze

  def initialize(deal)
    @deal = deal
  end

  def dispatch_pending
    deal.submissions.where(status: "pending").order(:id).each { |submission| dispatch(submission) }
    deal.update!(status: "submitted") if deal.submissions.reload.all?(&:sent?)
  end

  def dispatch(submission)
    client = CLIENTS.fetch(submission.service).new
    Rails.logger.info(
      "[SubmissionDispatcher] #{submission.kind} #{deal.deal_number} -> " \
      "#{submission.service}#{submission.path} #{submission.payload.to_json}"
    )
    response = client.post(submission.path, submission.payload, idempotency_key: submission.idempotency_key)

    submission.update!(
      status: response.success? ? "sent" : "failed",
      response_status: response.status,
      response_body: response.body,
      sent_at: Time.current
    )
    record_temp_tag(submission, response) if submission.kind == "temp_tag" && response.success?
    submission
  end

  private

  attr_reader :deal

  def record_temp_tag(submission, response)
    deal.temp_tags.create!(
      tag_number: response.body["tag_number"],
      issued_on: Date.iso8601(submission.payload["issued_on"]),
      expires_on: Date.iso8601(submission.payload["expires_on"]),
      reason: submission.payload["reissue"] ? "reissue" : "delivery"
    )
  end
end
