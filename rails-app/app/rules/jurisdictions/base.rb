module Jurisdictions
  # Shared shape of every jurisdiction's registration rules. Subclasses provide fees, documents
  # and the temp tag / title / lien policy; this class assembles the packet and the outbound
  # submissions from them.
  class Base
    NO_LIEN = { "required" => false, "method" => "none", "due_on" => nil }.freeze

    attr_reader :deal, :buyer

    def initialize(deal)
      @deal = deal
      @buyer = deal.buyer
    end

    def code
      self.class::CODE
    end

    def currency
      "USD"
    end

    def delivery_date
      deal.delivered_at.to_date
    end

    def resident?
      buyer.residence_jurisdiction.to_s.upcase == code
    end

    def registers_vehicle?
      resident?
    end

    def packet_attributes
      rejected = rejection_codes
      return rejected_packet(rejected) if rejected.any?

      fees = fee_lines
      {
        jurisdiction: code,
        currency: currency,
        fee_lines: fees.map { |c, amount| { "code" => c, "amount_cents" => amount } },
        total_cents: fees.sum { |_, amount| amount },
        documents: documents_required,
        temp_tag: temp_tag,
        title: title,
        lien_filing: lien_filing,
        submission_due_on: submission_due_on,
        warnings: warning_codes,
        rejections: []
      }
    end

    def submissions_for(packet)
      return [] if packet.rejected?

      list = []
      list << registration_submission(packet) if registers_vehicle?
      list << title_submission(packet) if packet.title["issued"]
      list << temp_tag_submission(packet) if packet.issue_temp_tag?
      case packet.lien_method
      when "elt"
        list << elt_submission(packet)
      when "ppsa"
        list << ppsa_submission(packet)
      end
      list
    end

    def rejection_codes
      codes = []
      codes << "REJ_USED_VEHICLE" unless deal.new_vehicle?
      codes << "REJ_MISSING_DRIVER_LICENCE" if buyer.needs_driver_licence? && buyer.driver_licence_number.blank?
      codes << "REJ_MISSING_LESSOR" if buyer.lease? && deal.lessor_name.blank?
      codes
    end

    def warning_codes
      []
    end

    def fee_lines
      raise NotImplementedError
    end

    def documents_required
      raise NotImplementedError
    end

    def temp_tag_days
      raise NotImplementedError
    end

    def issue_temp_tag?
      true
    end

    def temp_tag_issue_date
      delivery_date
    end

    def temp_tag
      return { "issue" => false, "valid_days" => 0, "expires_on" => nil } unless issue_temp_tag?

      days = temp_tag_days
      { "issue" => true, "valid_days" => days, "expires_on" => (temp_tag_issue_date + days).iso8601 }
    end

    def title_issued?
      resident?
    end

    def electronic_title?
      deal.financed?
    end

    def title
      {
        "issued" => title_issued?,
        "owner_of_record" => deal.owner_names,
        "lienholder_of_record" => title_issued? ? deal.lienholder_name : nil,
        "electronic" => title_issued? && electronic_title?
      }
    end

    def lien_method
      "elt"
    end

    def lien_due_days
      raise NotImplementedError
    end

    def lien_required?
      deal.financed?
    end

    def lien_filing
      return NO_LIEN.dup unless lien_required?

      { "required" => true, "method" => lien_method, "due_on" => (delivery_date + lien_due_days).iso8601 }
    end

    def submission_due_days
      raise NotImplementedError
    end

    def submission_due_on
      delivery_date + submission_due_days
    end

    def registrant
      {
        "name" => buyer.full_name,
        "street" => buyer.street,
        "city" => buyer.city,
        "county" => buyer.county,
        "postal_code" => buyer.postal_code,
        "driver_licence_number" => buyer.driver_licence_number
      }
    end

    private

    def rejected_packet(codes)
      {
        jurisdiction: code,
        currency: currency,
        fee_lines: [],
        total_cents: 0,
        documents: [],
        temp_tag: { "issue" => false, "valid_days" => 0, "expires_on" => nil },
        title: { "issued" => false, "owner_of_record" => [], "lienholder_of_record" => nil, "electronic" => false },
        lien_filing: NO_LIEN.dup,
        submission_due_on: nil,
        warnings: [],
        rejections: codes
      }
    end

    def fee_payload(packet)
      packet.fee_lines.map { |line| { "code" => line["code"], "amount_cents" => line["amount_cents"] } }
    end

    def registration_submission(packet)
      {
        kind: "registration_application",
        service: "dmv",
        path: "/registrations",
        payload: {
          "deal_id" => deal.deal_number,
          "jurisdiction" => code,
          "vin" => deal.vin,
          "model" => deal.model,
          "registrant" => registrant,
          "fees" => fee_payload(packet),
          "total_cents" => packet.total_cents,
          "currency" => packet.currency
        }
      }
    end

    def title_submission(packet)
      lienholder = if deal.financed?
                     { "name" => deal.lienholder_name, "elt_id" => deal.lienholder_elt_id }
                   end
      {
        kind: "title_application",
        service: "dmv",
        path: "/titles",
        payload: {
          "deal_id" => deal.deal_number,
          "jurisdiction" => code,
          "vin" => deal.vin,
          "owners" => packet.title["owner_of_record"],
          "lienholder" => lienholder,
          "electronic" => packet.title["electronic"]
        }
      }
    end

    def temp_tag_submission(packet)
      {
        kind: "temp_tag",
        service: "dmv",
        path: "/temp-tags",
        payload: {
          "deal_id" => deal.deal_number,
          "jurisdiction" => code,
          "vin" => deal.vin,
          "issued_on" => temp_tag_issue_date.iso8601,
          "expires_on" => packet.temp_tag["expires_on"],
          "valid_days" => packet.temp_tag["valid_days"]
        }
      }
    end

    def elt_submission(packet)
      {
        kind: "lien_filing",
        service: "elt",
        path: "/liens",
        payload: {
          "deal_id" => deal.deal_number,
          "jurisdiction" => code,
          "vin" => deal.vin,
          "elt_id" => deal.lienholder_elt_id,
          "lienholder_name" => deal.lienholder_name,
          "debtor_name" => buyer.full_name,
          "due_on" => packet.lien_filing["due_on"]
        }
      }
    end

    def ppsa_submission(packet)
      {
        kind: "lien_filing",
        service: "ppsa",
        path: "/registrations",
        payload: {
          "deal_id" => deal.deal_number,
          "vin" => deal.vin,
          "debtor" => {
            "name" => buyer.full_name,
            "street" => buyer.street,
            "city" => buyer.city,
            "postal_code" => buyer.postal_code
          },
          "secured_party" => deal.lienholder_name,
          "collateral_class" => "MV",
          "period_years" => 5,
          "due_on" => packet.lien_filing["due_on"]
        }
      }
    end
  end
end
