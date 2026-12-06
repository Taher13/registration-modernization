module Api
  module V1
    class PacketsController < BaseController
      def show
        packet = find_deal!.registration_packet
        return render(json: { error: "registration not prepared" }, status: :not_found) unless packet

        render json: packet.as_packet_json
      end
    end
  end
end
