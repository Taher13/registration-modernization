class RegistrationPreparer
  def self.call(deal)
    new(deal).call
  end

  def initialize(deal)
    @deal = deal
  end

  def call
    return deal.registration_packet if deal.registration_prepared?

    packet = nil
    Deal.transaction do
      packet = deal.create_registration_packet!(deal.rules.packet_attributes)
      deal.rules.submissions_for(packet).each do |submission|
        deal.submissions.create!(
          kind: submission[:kind],
          service: submission[:service],
          path: submission[:path],
          payload: submission[:payload],
          idempotency_key: "#{deal.deal_number}:#{submission[:kind]}"
        )
      end
      deal.update!(status: "registration_prepared")
    end

    SubmissionDispatcher.new(deal).dispatch_pending
    packet
  end

  private

  attr_reader :deal
end
