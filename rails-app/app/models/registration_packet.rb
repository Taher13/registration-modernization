class RegistrationPacket < ApplicationRecord
  belongs_to :deal

  before_create { self.prepared_at ||= Time.current }

  def rejected?
    rejections.any?
  end

  def issue_temp_tag?
    temp_tag["issue"] == true
  end

  def lien_method
    lien_filing["method"]
  end

  def as_packet_json
    {
      deal_id: deal.deal_number,
      jurisdiction: jurisdiction,
      currency: currency,
      fees: fee_lines.map { |line| { code: line["code"], amount_cents: line["amount_cents"], currency: currency } },
      total_cents: total_cents,
      documents: documents,
      temp_tag: temp_tag,
      title: title,
      lien_filing: lien_filing,
      submission_due_on: submission_due_on&.iso8601,
      warnings: warnings,
      rejections: rejections
    }
  end
end
