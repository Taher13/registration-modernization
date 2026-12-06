module Api
  module V1
    class RegistrationsController < BaseController
      def create
        deal = find_deal!
        already_prepared = deal.registration_prepared?
        packet = RegistrationPreparer.call(deal)
        render json: packet.as_packet_json, status: already_prepared ? :ok : :created
      end
    end
  end
end
